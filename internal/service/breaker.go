package service

import (
	"errors"
	"sync"
	"time"

	"skinapi/internal/config"
)

// A provider that fails several times in a row (timeouts, 5xx, rate limits) is skipped for a
// short cooldown instead of making every lookup wait for it. The skipped lookup is reported
// as "unavailable", exactly as if the provider had failed, so nothing is cached as a miss.
// Admin-tunable (BREAKER_FAILURES / BREAKER_COOLDOWN_SECONDS): defaults are high so bursts
// of legit traffic (hundreds of lookups) never open the breaker — only a prolonged hard
// outage should.
var (
	// max(1, …): 0 would open the breaker on the first failure.
	breakerFailures = max(1, config.EnvInt("BREAKER_FAILURES", 10000))
	breakerCooldown = time.Duration(config.EnvInt("BREAKER_COOLDOWN_SECONDS", 30)) * time.Second
)

var errBreakerOpen = errors.New("provider circuit open")

type breaker struct {
	mu sync.Mutex
	m  map[string]*bstate
}

type bstate struct {
	fails int
	until time.Time // while in the future, the provider is skipped
	probe bool      // a probe was let through and has not been recorded yet
}

// allow reports whether provider name may be asked now. After the cooldown a single probe is
// let through to test if the provider recovered; while that probe is in flight the provider
// is skipped, so a queued lookup does not let the whole herd hit it at once.
func (b *breaker) allow(name string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.m[name]
	if st == nil {
		return true
	}
	if now.Before(st.until) {
		return false
	}
	if st.probe {
		return false
	}
	st.probe = true
	return true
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
		st.fails, st.until, st.probe = 0, time.Time{}, false
		return
	}
	st.fails++
	if st.fails >= breakerFailures {
		st.until = now.Add(breakerCooldown)
	}
	st.probe = false
}
