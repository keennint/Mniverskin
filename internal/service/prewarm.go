package service

import (
	"context"
	"time"

	"skinapi/internal/metrics"
)

// StartPrewarm refreshes popular lookups shortly before they expire, so the next request
// after expiry is still a cache hit. Returns a stop function that must be called on shutdown
// to avoid a goroutine leak. The context is also respected.
func (s *Service) StartPrewarm(ctx context.Context, every time.Duration) func() {
	stopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		t := time.NewTicker(every)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				s.prewarm(time.Now())
			case <-stopCtx.Done():
				return
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (s *Service) prewarm(now time.Time) {
	s.hot.Range(func(k, v any) bool {
		key, h := k.(string), v.(*hotKey)
		n := h.hits.Swap(0)
		h.score.Store(h.score.Load()/2 + n)
		if n == 0 {
			h.idle.Add(1)
		} else {
			h.idle.Store(0)
		}
		if h.idle.Load() >= hotIdlePasses {
			// Only the pass that actually evicts the live entry decrements hotN,
			// so two passes racing on the same key cannot double-count.
			if s.hot.CompareAndDelete(key, h) {
				s.hotN.Add(-1)
			}
			return true
		}
		exp, ok := s.cache.Expiry(key)
		if ok && h.score.Load() >= prewarmScore && exp.Sub(now) < prewarmWindow {
			metrics.Inc("prewarm_refreshes_total")
			// Keep the cached skin as the fallback so a refresh that hits a provider outage
			// serves the still-valid copy (degraded) instead of evicting it to "unavailable".
			var prev *Result
			if cur, _, got := s.cache.GetStale(key); got && cur.Status == Found {
				prev = &cur
			}
			s.start(key, h.q, prev)
		}
		return true
	})
}
