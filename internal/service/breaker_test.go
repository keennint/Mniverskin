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
