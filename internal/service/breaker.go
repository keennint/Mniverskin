package service

import (
	"errors"
	"sync"
	"time"
)

// A provider that fails several times in a row (timeouts, 5xx, rate limits) is skipped for a
// short cooldown instead of making every lookup wait for it. The skipped lookup is reported
// as "unavailable", exactly as if the provider had failed, so nothing is cached as a miss.
const (
	breakerFailures = 3
	breakerCooldown = 20 * time.Second
)

var errBreakerOpen = errors.New("provider circuit open")

type breaker struct {
	mu sync.Mutex
	m  map[string]*bstate
}

type bstate struct {
	fails int
	until time.Time // while in the future, the provider is skipped
}

// allow reports whether provider name may be asked now. After the cooldown one probe is let
// through; if it fails the circuit re-opens at once.
func (b *breaker) allow(name string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.m[name]
	return st == nil || !now.Before(st.until)
}

func (b *breaker) record(name string, failed bool, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil {
		b.m = map[string]*bstate{}
	}
	st := b.m[name]
	if st == nil {
		st = &bstate{}
		b.m[name] = st
	}
	if !failed {
		st.fails, st.until = 0, time.Time{}
		return
	}
	st.fails++
	if st.fails >= breakerFailures {
		st.until = now.Add(breakerCooldown)
	}
}
