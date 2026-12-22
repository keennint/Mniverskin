// Package httpx is the shared HTTP client for providers: timeouts, size caps,
// one retry on transient failures, and a small circuit breaker.
package httpx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"skinapi/internal/config"
	"skinapi/internal/skin"
)

const UserAgent = "SkinAPI/1.0"

// isReservedIP checks if an IP is in a reserved range that should not be
// accessible from texture URLs (private, CGNAT, loopback, link-local, etc.).
// CGNAT 100.64/10 is included for Tailscale/ISP-internal services.
func isReservedIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsLinkLocalMulticast() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
		return true
	}
	if ip.IsPrivate() {
		return true
	}
	// Multicast 224/4; also covers reserved 240/4 (future use)
	if ip4 := ip.To4(); ip4 != nil && ip4[0] >= 224 {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// 0.0.0.0/8 ("this network"; only exact 0.0.0.0 is IsUnspecified)
		if ip4[0] == 0 {
			return true
		}
		// CGNAT range 100.64/10 (Tailscale, ISP-internal services)
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
		// 198.18/15 (benchmark testing range)
		if ip4[0] == 198 && ip4[1] >= 18 && ip4[1] <= 19 {
			return true
		}
		// 192.0.0/24 (IETF protocol assignments)
		if ip4[0] == 192 && ip4[1] == 0 && ip4[2] == 0 {
			return true
		}
	}
	return false
}

type Client struct {
	name  string
	http  *http.Client
	ua    string
	mu    sync.Mutex
	fails int
	// failLimit is how many consecutive failures open the circuit. 10,000 by
	// design: bursts of legit traffic (100s of lookups) must not trip it, only
	// a prolonged hard outage should. Tests lower it to trip quickly.
	// Admin-tunable via BREAKER_FAILURES / BREAKER_COOLDOWN_SECONDS.
	failLimit int
	openTil   time.Time
	probing   bool // a probe request is in flight after the cooldown
}

var (
	// max(1, …): 0 would open the breaker on the first failure.
	breakerFailLimit   = max(1, config.EnvInt("BREAKER_FAILURES", 10000))
	breakerCooldownDur = time.Duration(config.EnvInt("BREAKER_COOLDOWN_SECONDS", 30)) * time.Second
)

func New(name string, timeout time.Duration, userAgent string) *Client {
	if userAgent == "" {
		userAgent = UserAgent
	}
	return &Client{name: name, http: &http.Client{Timeout: timeout, Transport: transport.Clone()}, ua: userAgent, failLimit: breakerFailLimit}
}

// NewWithHTTP wraps an existing http.Client (used in tests).
func NewWithHTTP(name string, c *http.Client) *Client {
	return &Client{name: name, http: c, ua: UserAgent, failLimit: breakerFailLimit}
}

// transport is the template every provider clones: each client then owns its own
// connection pool, so one provider's churn cannot evict another's idle connections.
// The default keeps only 2 idle connections per host, so bursts of lookups to one
// source re-dial and redo TLS handshakes over and over.
var transport = func() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns = 512
	t.MaxIdleConnsPerHost = 64
	t.IdleConnTimeout = 90 * time.Second
	t.ForceAttemptHTTP2 = true
	return t
}()

// pause waits d, returning early (false) when ctx ends.
func pause(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// allow admits a request. While the circuit is closed every request is admitted.
// After a cooldown expires (openTil non-zero and in the past) only one probe runs;
// probe reports whether this request is that probe.
func (c *Client) allow() (admitted, probe bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if now.Before(c.openTil) {
		return false, false // circuit open
	}
	if c.openTil.IsZero() {
		return true, false // circuit closed
	}
	if c.probing {
		return false, false // another probe already in flight
	}
	c.probing = true
	return true, true
}

// allowed reports whether the breaker admits a normal request (used in tests).
func (c *Client) allowed() bool {
	ok, probe := c.allow()
	if probe {
		c.release(true)
	}
	return ok
}

// release frees a probe slot without counting the attempt as a provider failure
// (used when the caller's context was cancelled).
func (c *Client) release(probe bool) {
	if !probe {
		return
	}
	c.mu.Lock()
	c.probing = false
	c.mu.Unlock()
}

func (c *Client) record(probe, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if probe {
		c.probing = false
		if ok {
			c.fails = 0
			c.openTil = time.Time{} // circuit closed
		} else {
			c.fails = 0
			c.openTil = time.Now().Add(breakerCooldownDur) // failed probe re-opens at once
		}
		return
	}
	if !c.openTil.IsZero() {
		return // circuit opened while this request was in flight: ignore the late result
	}
	if ok {
		c.fails = 0
		return
	}
	if c.fails++; c.fails >= c.failLimit {
		c.openTil = time.Now().Add(breakerCooldownDur)
		c.fails = 0
	}
}

func unavailable(name, why string) error {
	return fmt.Errorf("%w: %s %s", skin.ErrUnavailable, name, why)
}

// Get performs a GET. The caller must close the body. 429 and 5xx become ErrUnavailable;
// 404 and 204 become ErrNotFound; any other non-2xx is ErrNotFound too.
func (c *Client) Get(ctx context.Context, url string) (*http.Response, error) {
	admitted, probe := c.allow()
	if !admitted {
		return nil, unavailable(c.name, "circuit open")
	}
	// Every admitted request settles exactly once — even on ctx cancel — so a
	// cancelled probe can never leave the breaker stuck rejecting the provider.
	// Cancellation releases a probe without counting as an upstream failure.
	ok, cancelled := false, false
	defer func() {
		if cancelled {
			c.release(probe)
			return
		}
		c.record(probe, ok)
	}()
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", c.ua)
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				cancelled = true
				return nil, ctx.Err()
			}
			lastErr = unavailable(c.name, err.Error())
			if !pause(ctx, 200*time.Millisecond) {
				cancelled = true
				return nil, ctx.Err()
			}
			continue
		}
		err, recordOk := c.mapStatus(resp.StatusCode)
		if err != nil {
			resp.Body.Close()
			if recordOk { // not-found style: a definitive answer
				ok = true
				return nil, err
			}
			// Retry on 429 (rate limit) and 5xx (server errors).
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				lastErr = err
				backoff := 200 * time.Millisecond
				if resp.StatusCode == http.StatusTooManyRequests {
					if ra := resp.Header.Get("Retry-After"); ra != "" {
						if secs, err := strconv.Atoi(ra); err == nil && secs > 0 && secs < 60 {
							backoff = time.Duration(secs) * time.Second
						}
					}
				}
				// Add ±10% jitter to avoid thundering herd on recovery.
				jitter := time.Duration(rand.Int64N(int64(backoff) / 10))
				if rand.IntN(2) == 0 {
					backoff -= jitter
				} else {
					backoff += jitter
				}
				if !pause(ctx, backoff) {
					cancelled = true
					return nil, ctx.Err()
				}
				continue
			}
			return nil, err
		}
		ok = true
		return resp, nil
	}
	return nil, lastErr
}

// mapStatus maps an HTTP status code to the appropriate skin error.
// Returns (error, recordOk) where recordOk=true means record success for breaker.
func (c *Client) mapStatus(code int) (error, bool) {
	switch {
	case code == http.StatusTooManyRequests || code >= 500:
		return unavailable(c.name, fmt.Sprintf("answered %d", code)), false
	case code == http.StatusNotFound || code == http.StatusGone || code == http.StatusNoContent:
		return skin.ErrNotFound, true
	case code == http.StatusUnauthorized || code == http.StatusForbidden ||
		code == http.StatusProxyAuthRequired || code == http.StatusRequestTimeout ||
		code == http.StatusTooEarly:
		return unavailable(c.name, fmt.Sprintf("answered %d", code)), false
	case code >= 400 && code < 500:
		return skin.ErrNotFound, true
	case code >= 300:
		return unavailable(c.name, fmt.Sprintf("answered %d", code)), false
	}
	return nil, true
}

// GetBytes fetches a body capped at limit bytes.
func (c *Client) GetBytes(ctx context.Context, url string, limit int64) ([]byte, error) {
	resp, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	return c.readCapped(resp.Body, limit)
}

// mapFetchErr maps a GetBytes error for texture endpoints: known errors pass
// through, oversize warns first. Any unknown error (dropped connection,
// canceled context) is transient: report unavailable, never a definitive
// not-found (120s negative cache).
func (c *Client) mapFetchErr(err error, kind, url string) error {
	switch {
	case err == nil, errors.Is(err, skin.ErrUnavailable), errors.Is(err, skin.ErrNotFound):
		return err
	case errors.Is(err, skin.ErrTooLarge):
		slog.Warn(kind+" too large", "source", c.name, "url", url, "err", err)
		return err
	default:
		return skin.ErrUnavailable
	}
}

// Texture downloads and validates a skin PNG. A bad texture means "no skin" from this source.
func (c *Client) Texture(ctx context.Context, url string, slim bool) (*skin.Skin, error) {
	b, err := c.GetBytes(ctx, url, skin.MaxTextureBytes)
	if err != nil {
		return nil, c.mapFetchErr(err, "texture", url)
	}
	s, err := skin.Decode(b, slim)
	if err != nil {
		if errors.Is(err, skin.ErrTooLarge) {
			slog.Warn("texture too large", "source", c.name, "url", url, "err", err)
			return nil, err
		}
		return nil, skin.ErrNotFound
	}
	return s, nil
}

// Do sends a prepared request (e.g. POST) with the same retry, breaker and
// error mapping as Get, and returns the body capped at limit bytes.
func (c *Client) Do(req *http.Request, limit int64) ([]byte, error) {
	admitted, probe := c.allow()
	if !admitted {
		return nil, unavailable(c.name, "circuit open")
	}
	ok, cancelled := false, false
	defer func() {
		if cancelled {
			c.release(probe)
			return
		}
		c.record(probe, ok)
	}()
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.http.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			cancelled = true
			return nil, req.Context().Err()
		}
		return nil, unavailable(c.name, err.Error())
	}
	defer resp.Body.Close()
	err, recordOk := c.mapStatus(resp.StatusCode)
	if err != nil {
		ok = recordOk // not-found style is a definitive answer
		return nil, err
	}
	ok = true
	return c.readCapped(resp.Body, limit)
}

// readCapped reads a body of at most limit bytes.
func (c *Client) readCapped(body io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, unavailable(c.name, err.Error())
	}
	if int64(len(b)) > limit {
		return nil, skin.ErrTooLarge
	}
	return b, nil
}

// Cape downloads a cape PNG (64x32 or a multiple, or the 22x17 legacy layout) and
// returns it unchanged. A bad texture means "no cape".
func (c *Client) Cape(ctx context.Context, url string) ([]byte, error) {
	b, err := c.GetBytes(ctx, url, skin.MaxBytes)
	if err != nil {
		return nil, c.mapFetchErr(err, "cape", url)
	}
	if !skin.ValidCape(b) {
		return nil, skin.ErrNotFound
	}
	return b, nil
}

// SafeTextureURL validates a texture URL taken from an upstream profile:
// http(s) with a host and no userinfo, no localhost/*.local/*.internal names
// and no loopback/private/link-local/unspecified literal IPs. The scheme is
// forced to https.
func SafeTextureURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", skin.ErrNotFound
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", skin.ErrNotFound
	}
	if ip := net.ParseIP(host); ip != nil {
		if isReservedIP(ip) {
			return "", skin.ErrNotFound
		}
	}
	u.Scheme = "https"
	// Literal-IP checks above do not cover a public hostname resolving to a private IP (DNS rebinding);
	// SafeTextureClient also blocks private/reserved resolved IPs at dial time.
	return u.String(), nil
}

// SafeTextureClient is an http.Client for texture hosts: it blocks private and
// reserved resolved IPs at dial time (anti DNS rebinding) and refuses redirects
// to URLs that fail SafeTextureURL.
func SafeTextureClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if isReservedIP(ip) {
				return fmt.Errorf("blocked private address")
			}
			return nil
		},
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.DialContext = dialer.DialContext
	return &http.Client{
		Timeout:   timeout,
		Transport: t,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if _, err := SafeTextureURL(req.URL.String()); err != nil {
				return fmt.Errorf("blocked redirect target")
			}
			return nil
		},
	}
}

// SameHostClient is an http.Client for texture fetches from one operator-configured
// server: redirects must stay on host. No dial-time IP block, so private-network
// instances (self-hosted Blessing Skin sites, Tailscale) keep working.
//
// The host compare is case-insensitive (RFC 952/1123). An explicit default port
// like :443 counts as a different host, which fails closed — a same-site
// redirect rewritten that way is refused and the provider falls back rather
// than being fooled.
//
// Redirect hops are capped at 2, matching SafeTextureClient's policy (fail-closed).
func SameHostClient(timeout time.Duration, host string) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: transport.Clone(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return fmt.Errorf("too many redirects")
			}
			if !strings.EqualFold(req.URL.Host, host) {
				return fmt.Errorf("redirect to %q left %q", req.URL.Host, host)
			}
			return nil
		},
	}
}
