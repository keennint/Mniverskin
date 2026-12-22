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
// outage should. For a 1200-player bot: lookup budget 450/min = 7.5/sec, so 1500 failures
// = 200 sec (~3 min) before circuit opens; stagger+adaptive handles per-request failover,
// breaker caps herd effect.
var (
	// max(1, …): 0 would open the breaker on the first failure. Minimum practical value ~300.
	breakerFailures = max(1, config.EnvInt("BREAKER_FAILURES", 1500))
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
	probe bool      // a half-open probe was let through and has not settled yet
}

// allow reports whether provider name may be asked now, and whether this call is the
// half-open probe after a tripped circuit's cooldown. A closed circuit admits every call;
// while a probe is in flight the provider is skipped so a queued lookup does not let the
// whole herd hit a just-recovered source at once.
func (b *breaker) allow(name string, now time.Time) (allowed, probe bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.m[name]
	if st == nil {
		return true, false
	}
	if now.Before(st.until) {
		return false, false
	}
	if st.until.IsZero() {
		return true, false // circuit closed
	}
	if st.probe {
		return false, false // a probe is already in flight
	}
	st.probe = true
	return true, true
}

// release clears an unsettled probe without recording an outcome (the call was skipped or
// cancelled, so it says nothing about provider health). Without this a released probe would
// leave the provider skipped forever.
func (b *breaker) release(name string, probe bool) {
	if !probe {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if st := b.m[name]; st != nil {
		st.probe = false
	}
}

func (b *breaker) record(name string, probe, failed bool, now time.Time) {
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
	if !probe && !st.until.IsZero() {
		return // circuit opened while this call was in flight: ignore its late result
	}
	if !failed {
		st.fails, st.until, st.probe = 0, time.Time{}, false
		return
	}
	if probe {
		st.probe = false
		st.until = now.Add(breakerCooldown) // a failed probe re-opens at once
		return
	}
	st.fails++
	if st.fails >= breakerFailures {
		st.until = now.Add(breakerCooldown)
	}
}
