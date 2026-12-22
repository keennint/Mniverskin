package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"skinapi/internal/metrics"
	"skinapi/internal/provider"
	"skinapi/internal/skin"
)

// TraceEvent is one provider call inside a traced lookup. Times are milliseconds since the lookup began.
type TraceEvent struct {
	Provider string `json:"provider"`
	StartMs  int64  `json:"startMs"`
	EndMs    int64  `json:"endMs"`
	// Outcome is one of: found, not_found, error, skipped, breaker_open, cancelled, not_asked.
	Outcome string `json:"outcome"`
	Error   string `json:"error,omitempty"`
	Winner  bool   `json:"winner,omitempty"`
}

// TraceResult describes how one uncached lookup was answered.
type TraceResult struct {
	Player     string       `json:"player"`
	Order      []string     `json:"order"`
	StaggerMs  int64        `json:"staggerMs"`
	CacheState string       `json:"cacheState"` // what a normal request would have hit: fresh, stale or miss
	Status     string       `json:"status"`
	Source     string       `json:"source,omitempty"`
	TotalMs    int64        `json:"totalMs"`
	Events     []TraceEvent `json:"events"`
}

type tracer struct {
	t0 time.Time
	mu sync.Mutex
	ev []TraceEvent
}

type traceKey struct{}

func (t *tracer) add(p string, start, end time.Time, outcome string, err error) {
	e := TraceEvent{Provider: p, StartMs: start.Sub(t.t0).Milliseconds(), EndMs: end.Sub(t.t0).Milliseconds(), Outcome: outcome}
	if err != nil && outcome == "error" {
		e.Error = err.Error()
	}
	t.mu.Lock()
	t.ev = append(t.ev, e)
	t.mu.Unlock()
}

// note records a provider call in the trace carried by ctx, if any.
func note(ctx context.Context, p string, start time.Time, err error) {
	t, _ := ctx.Value(traceKey{}).(*tracer)
	if t == nil {
		return
	}
	outcome := "found"
	switch {
	case errors.Is(err, errSkip):
		outcome = "skipped"
	case errors.Is(err, errBreakerOpen):
		outcome = "breaker_open"
	case errors.Is(err, skin.ErrNotFound):
		outcome = "not_found"
	case ctx.Err() != nil:
		outcome = "cancelled"
	case err != nil:
		outcome = "error"
	}
	t.add(p, start, time.Now(), outcome, err)
}

// Trace runs one real lookup that bypasses the cache and reports what each provider did and when.
// The result is not stored, so tracing never changes what normal requests see.
// The skin is returned (nil when nothing was found) so callers can time renders of it.
func (s *Service) Trace(ctx context.Context, player, priority string) (TraceResult, *skin.Skin) {
	order := s.orderOrDefault(priority)
	if id, isUUID := provider.ParseUUID(player); isUUID {
		player = id
	}
	key := strings.ToLower(player) + ":" + orderKey(order)
	state := "miss"
	if _, fresh, ok := s.cache.GetStale(key); ok {
		state = "stale"
		if fresh {
			state = "fresh"
		}
	}
	var sk *skin.Skin
	// /trace bypasses the cache, so it must still honor the lookup budget:
	// without this, a flood of trace requests would hammer the providers
	// directly, around the protection the budget was added for.
	if !s.admit() {
		metrics.Inc("lookups_shed_total") // a shed trace admission is a shed provider-lookup
		return TraceResult{Player: player, CacheState: state, Status: "unavailable"}, nil
	}
	defer s.release()
	t := &tracer{t0: time.Now()}
	res, _ := s.query(context.WithValue(ctx, traceKey{}, t), player, order)
	out := TraceResult{Player: player, StaggerMs: s.stagger.Milliseconds(), CacheState: state,
		TotalMs: time.Since(t.t0).Milliseconds()}
	switch res.Status {
	case Found:
		out.Status = "found"
		if res.Skin != nil {
			out.Source = res.Skin.Source
			sk = res.Skin
		}
	case NotFound:
		out.Status = "not_found"
	default:
		out.Status = "unavailable"
	}
	t.mu.Lock()
	seen := map[string]bool{}
	for _, e := range t.ev {
		seen[e.Provider] = true
		if e.Outcome == "found" && e.Provider == out.Source {
			e.Winner = true
		}
		out.Events = append(out.Events, e)
	}
	t.mu.Unlock()
	for _, p := range order {
		out.Order = append(out.Order, p.Name())
		if !seen[p.Name()] {
			out.Events = append(out.Events, TraceEvent{Provider: p.Name(), StartMs: out.TotalMs, EndMs: out.TotalMs, Outcome: "not_asked"})
		}
	}
	return out, sk
}
