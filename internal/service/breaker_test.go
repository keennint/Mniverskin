package service

import (
	"testing"
	"time"
)

func TestBreakerOpensAndRecovers(t *testing.T) {
	var b breaker
	now := time.Now()
	for i := 0; i < breakerFailures; i++ {
		if !b.allow("p", now) {
			t.Fatal("closed circuit must allow")
		}
		b.record("p", true, now)
	}
	if b.allow("p", now.Add(time.Second)) {
		t.Fatal("circuit should be open after repeated failures")
	}
	if !b.allow("p", now.Add(breakerCooldown+time.Second)) {
		t.Fatal("circuit should let a probe through after the cooldown")
	}
	b.record("p", false, now.Add(breakerCooldown+time.Second))
	if !b.allow("p", now.Add(breakerCooldown+2*time.Second)) || !b.allow("q", now) {
		t.Fatal("success must close the circuit; other providers are unaffected")
	}
}

// After the cooldown only one probe may test the provider at a time, so a lookup that was
// queued behind an outage does not let the whole herd hit the just-recovered provider at once.
func TestBreakerSingleProbeAfterCooldown(t *testing.T) {
	var b breaker
	now := time.Now()
	for i := 0; i < breakerFailures; i++ {
		b.allow("p", now)
		b.record("p", true, now)
	}
	t1 := now.Add(breakerCooldown + time.Second)
	if !b.allow("p", t1) {
		t.Fatal("the first caller after the cooldown must be the probe")
	}
	if b.allow("p", t1) {
		t.Fatal("only one probe may be in flight at a time")
	}
	b.record("p", true, t1)
	if b.allow("p", now.Add(breakerCooldown+2*time.Second)) {
		t.Fatal("a failed probe must re-open the circuit")
	}
	if !b.allow("p", now.Add(2*breakerCooldown+2*time.Second)) {
		t.Fatal("a fresh probe is allowed after the re-opened cooldown")
	}
}
