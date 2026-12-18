// Package ratelimit is a per-key fixed-window limiter.
package ratelimit

import (
	"sync"
	"time"
)

// shortcut: fixed window admits a ~2x burst across minute edges (full quota just before and just after the reset), the render scheduler caps the damage; switch to a token bucket if request floods cost more than renders.
type window struct {
	start time.Time
	n     int
}

type Limiter struct {
	mu     sync.Mutex
	limit  int
	hits   map[string]*window
	sweepA time.Time
}

func New(perMinute int) *Limiter {
	return &Limiter{limit: perMinute, hits: map[string]*window{}}
}

// Allow reports whether key may proceed.
func (l *Limiter) Allow(key string) bool {
	if l == nil || l.limit <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.sweepA) > time.Minute {
		for k, w := range l.hits {
			if now.Sub(w.start) >= time.Minute {
				delete(l.hits, k)
			}
		}
		l.sweepA = now
	}
	w := l.hits[key]
	if w == nil || now.Sub(w.start) >= time.Minute {
		w = &window{start: now}
		l.hits[key] = w
	}
	w.n++
	return w.n <= l.limit
}
