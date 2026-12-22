// Package service resolves a player to a skin across providers, with caching and request coalescing.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"skinapi/internal/assets"
	"skinapi/internal/cache"
	"skinapi/internal/diskcache"
	"skinapi/internal/metrics"
	"skinapi/internal/provider"
	"skinapi/internal/ratelimit"
	"skinapi/internal/skin"
)

type Status int

const (
	Found Status = iota
	NotFound
	Unavailable
)

// Result is the outcome of a skin or cape lookup. Skin is set for skin lookups, Cape for cape lookups.
type Result struct {
	Status Status
	Skin   *skin.Skin
	Cape   []byte

	swr bool // a healthy hit that may be served stale while a refresh runs
}

const (
	hitTTL         = 10 * time.Minute
	defaultMissTTL = 5 * time.Minute
	unavailableTTL = 20 * time.Second // short: an outage should be retried soon, but not by every request
	lookupTimeout  = 25 * time.Second
	// DefaultStagger is how long a provider gets before the next one is also asked.
	DefaultStagger = 300 * time.Millisecond
	// staleFor is how long past its TTL a healthy result may still be served while it is refreshed in the background.
	staleFor         = time.Hour
	resultCacheBytes = 256 << 20
	// capeKeyPrefix cannot appear in a validated player name, so cape keys never
	// collide with skin keys for players like "cape:foo".
	capeKeyPrefix = "cape\x00"
)

type call struct {
	done chan struct{}
	res  Result
}

type Service struct {
	order    []provider.Provider
	cache    *cache.Cache[Result]
	mu       sync.Mutex
	inflight map[string]*call
	steve    *skin.Skin
	disk     *diskcache.Store
	stagger  time.Duration
	adaptive bool
	br       breaker
	missTTL  time.Duration      // how long "no such player" is remembered
	budget   *ratelimit.Limiter // caps uncached provider lookups per minute (flood protection)
	slots    chan struct{}      // bounds parallel provider lookups; nil = unlimited
	hot      sync.Map           // key -> *hotKey: lookups worth refreshing before they expire
	hotN     atomic.Int32
}

// hotKey tracks how popular a cache key is so it can be refreshed ahead of expiry.
// The counters are atomic so extra prewarm passes (tests, future callers) stay race-free;
// production runs a single pass.
type hotKey struct {
	q     func(context.Context) (Result, bool)
	hits  atomic.Int32 // hits since the last prewarm pass
	score atomic.Int32 // decayed hit count
	idle  atomic.Int32 // passes without a hit
}

const (
	maxHot        = 5000
	prewarmScore  = 3                // hits (decayed) before a key is refreshed ahead of time
	prewarmWindow = 45 * time.Second // refresh keys that expire within this
	hotIdlePasses = 40               // forget a key after this many passes without a hit
)

func resultCost(r Result) int64 {
	// Base cost accounts for key/map/list/struct overhead so negative results
	// are also bounded by the byte budget (not just decoded texture bytes).
	n := int64(1024)
	if r.Skin != nil {
		n += int64(len(r.Skin.PNG))
		if r.Skin.Image != nil {
			n += int64(len(r.Skin.Image.Pix))
		}
	}
	n += int64(len(r.Cape))
	return n
}

func newResultCache(maxBytes int64) *cache.Cache[Result] {
	rc := cache.New[Result](maxBytes, resultCost)
	rc.SetGrace(staleFor)
	return rc
}

// New builds a service whose default provider order is names.
func New(names []string) (*Service, error) {
	var order []provider.Provider
	seen := map[string]bool{}
	for _, n := range names {
		if seen[n] {
			continue // repeated PROVIDERS entry: first occurrence wins
		}
		seen[n] = true
		p, ok := provider.Get(n)
		if !ok {
			return nil, fmt.Errorf("unknown provider %q", n)
		}
		order = append(order, p)
	}
	if len(order) == 0 {
		return nil, fmt.Errorf("no providers configured")
	}
	steve, err := skin.Decode(assets.Steve, false)
	if err != nil {
		return nil, fmt.Errorf("bundled default skin: %w", err)
	}
	// Flood-protection knobs stay off here: api.New applies the configured values
	// via SetLookupLimits (the only production constructor path), so a standalone
	// New is deterministic instead of ambient-env dependent.
	return &Service{order: order, cache: newResultCache(resultCacheBytes), inflight: map[string]*call{}, steve: steve, stagger: DefaultStagger, missTTL: defaultMissTTL}, nil
}

// lookupSlots builds the provider-lookup semaphore; 0 disables the bound.
func lookupSlots(n int) chan struct{} {
	if n <= 0 {
		return nil
	}
	return make(chan struct{}, n)
}

// SetLookupLimits overrides the flood-protection knobs (api.New applies the configured values; tests override).
func (s *Service) SetLookupLimits(budgetPerMinute, maxConcurrent int) {
	s.budget = ratelimit.New(budgetPerMinute)
	s.slots = lookupSlots(maxConcurrent)
}

// admit reserves one provider-lookup slot and budget token. A cache hit never
// reaches this, so shedding only affects names no source has answered yet.
func (s *Service) admit() bool {
	if s.slots != nil {
		select {
		case s.slots <- struct{}{}:
		default:
			return false // too many lookups already in flight
		}
	}
	if s.budget != nil && !s.budget.Allow("new-lookups") {
		s.release()
		return false // minute budget for brand-new names exhausted
	}
	return true
}

func (s *Service) release() {
	if s.slots != nil {
		<-s.slots
	}
}

// Default is the bundled Steve skin.
func (s *Service) Default() *skin.Skin { return s.steve }

// Order applies ?priority= (distinct provider IDs, e.g. "213"); unlisted providers follow in default order.
// ok is false for repeated or unknown digits.
func (s *Service) Order(priority string) (order []provider.Provider, ok bool) {
	if priority == "" {
		return s.order, true
	}
	seen := map[int]bool{}
	for _, ch := range priority {
		if ch < '0' || ch > '9' {
			return nil, false
		}
		id := int(ch - '0')
		var p provider.Provider
		for _, c := range s.order {
			if c.ID() == id {
				p = c
			}
		}
		if p == nil || seen[id] {
			return nil, false
		}
		seen[id] = true
		order = append(order, p)
	}
	for _, p := range s.order {
		if !seen[p.ID()] {
			order = append(order, p)
		}
	}
	return order, true
}

// SetDisk makes results survive restarts and lets stale skins answer while sources are down.
func (s *Service) SetDisk(d *diskcache.Store) { s.disk = d }

// SetStagger sets how long a provider is given before the next one is asked as well
// (0 asks all at once). A provider that answers "not found" starts the next at once.
func (s *Service) SetStagger(d time.Duration) { s.stagger = d }

// SetMissTTL sets how long a lookup that no provider knew is remembered (default 5 minutes).
func (s *Service) SetMissTTL(d time.Duration) {
	if d > 0 {
		s.missTTL = d
	}
}

// SetAdaptive sizes each provider's head start from its observed latency instead of the fixed
// stagger: about 1.25x its smoothed response time, between a sixth of the stagger and twice it.
func (s *Service) SetAdaptive(on bool) { s.adaptive = on }

// wait is how long provider p gets before the next one is asked too.
func (s *Service) wait(p provider.Provider) time.Duration {
	if !s.adaptive {
		return s.stagger
	}
	lat, ok := metrics.Latency(p.Name())
	if !ok {
		return s.stagger
	}
	return min(max(lat*5/4, s.stagger/6), s.stagger*2)
}

func (s *Service) orderOrDefault(priority string) []provider.Provider {
	order, ok := s.Order(priority)
	if !ok {
		return s.order
	}
	return order
}

func orderKey(order []provider.Provider) string {
	var ids strings.Builder
	for _, p := range order {
		ids.WriteString(strconv.Itoa(p.ID()))
	}
	return ids.String()
}

// lookupKey normalizes UUIDs (dashed and plain forms share one cache entry) and builds the key.
func lookupKey(player string, order []provider.Provider) (string, string) {
	if id, isUUID := provider.ParseUUID(player); isUUID {
		player = id
	}
	return player, strings.ToLower(player) + ":" + orderKey(order)
}

// Lookup finds the player's skin. Concurrent lookups for the same key share one upstream run.
func (s *Service) Lookup(ctx context.Context, player, priority string) Result {
	order := s.orderOrDefault(priority)
	player, key := lookupKey(player, order)
	return s.do(ctx, key, func(ctx context.Context) (Result, bool) { return s.query(ctx, player, order) })
}

// LookupCape finds the player's cape from providers that serve one.
func (s *Service) LookupCape(ctx context.Context, player, priority string) Result {
	order := s.orderOrDefault(priority)
	player, key := lookupKey(player, order)
	return s.do(ctx, capeKeyPrefix+key, func(ctx context.Context) (Result, bool) { return s.queryCape(ctx, player, order) })
}

func (s *Service) do(ctx context.Context, key string, q func(context.Context) (Result, bool)) Result {
	r, fresh, ok := s.cache.GetStale(key)
	if ok {
		if h, found := s.hot.Load(key); found {
			h.(*hotKey).hits.Add(1)
		}
	}
	if ok && fresh {
		metrics.Inc("cache_hits_total")
		return r
	}
	if ok && r.swr {
		// Expired but healthy: answer now, refresh in the background for the next caller.
		metrics.Inc("stale_while_revalidate_total")
		s.start(key, q, &r)
		return r
	}
	c := s.start(key, q, nil)
	select {
	case <-c.done:
		return c.res
	case <-ctx.Done():
		return Result{Status: Unavailable}
	}
}

// start joins the running lookup for key or begins one. prev is the stale result to fall back on.
func (s *Service) start(key string, q func(context.Context) (Result, bool), prev *Result) *call {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, running := s.inflight[key]; running {
		return c
	}
	c := &call{done: make(chan struct{})}
	s.inflight[key] = c
	if _, known := s.hot.Load(key); !known && s.hotN.Load() < maxHot {
		s.hot.Store(key, &hotKey{q: q})
		s.hotN.Add(1)
	}
	// Not tied to any caller's context, so one client hanging up doesn't fail the others.
	go s.run(key, c, q, prev)
	return c
}

func (s *Service) run(key string, c *call, q func(context.Context) (Result, bool), prev *Result) {
	ctx, cancel := context.WithTimeout(context.Background(), lookupTimeout)
	defer cancel()

	stale := prev
	var res Result
	var degraded, fromDisk bool
	// The cache/cleanup tail lives in a defer so a panic in q is recovered as an
	// outage instead of leaking the inflight entry and hanging every waiter.
	defer func() {
		if r := recover(); r != nil {
			slog.Error("lookup panic", "key", key, "panic", r, "stack", string(debug.Stack()))
			res, degraded = Result{Status: Unavailable}, false
		}
		ttl := hitTTL
		switch {
		case res.Status == Found && degraded:
			ttl = unavailableTTL // may not be the player's real skin
		case res.Status == NotFound:
			ttl = s.missTTL
		case res.Status == Unavailable:
			ttl = unavailableTTL
		}
		res.swr = res.Status == Found && ttl == hitTTL
		s.cache.Set(key, res, ttl)
		c.res = res
		s.mu.Lock()
		delete(s.inflight, key)
		s.mu.Unlock()
		close(c.done)
	}()

	if r, age, ok := s.diskGet(key); ok {
		if (r.Status == Found && age < hitTTL) || (r.Status == NotFound && age < s.missTTL) {
			res, fromDisk = r, true
			metrics.Inc("disk_cache_hits_total")
		} else if r.Status == Found && stale == nil {
			stale = &r
		}
	}
	if !fromDisk {
		if s.admit() {
			defer s.release()
			metrics.Inc("lookups_total")
			res, degraded = q(ctx)
		} else {
			// Flood protection shed this lookup: answer as an outage so the caller
			// sees the degraded default (or 503/stale), never a provider hammer.
			metrics.Inc("lookups_shed_total")
			res = Result{Status: Unavailable}
		}
		switch {
		case res.Status == Unavailable && stale != nil:
			// Every source failed: an old copy beats an error.
			res, degraded = *stale, true
			metrics.Inc("stale_served_total")
		case res.Status != Unavailable && !degraded:
			s.diskSet(key, res)
		}
	}
}

// Peek returns the skin currently cached for a lookup (fresh or stale) without any network use.
func (s *Service) Peek(player, priority string) (*skin.Skin, bool) {
	order := s.orderOrDefault(priority)
	_, key := lookupKey(player, order)
	r, _, ok := s.cache.GetStale(key)
	if !ok || r.Status != Found || r.Skin == nil {
		return nil, false
	}
	return r.Skin, true
}
