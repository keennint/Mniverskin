package service

import (
	"context"
	"testing"
	"time"

	"skinapi/internal/skin"
)

func TestBreakerOpensAndRecovers(t *testing.T) {
	var b breaker
	now := time.Now()
	for i := 0; i < breakerFailures; i++ {
		if ok, _ := b.allow("p", now); !ok {
			t.Fatal("closed circuit must allow")
		}
		b.record("p", false, true, now)
	}
	if ok, _ := b.allow("p", now.Add(time.Second)); ok {
		t.Fatal("circuit should be open after repeated failures")
	}
	if ok, probe := b.allow("p", now.Add(breakerCooldown+time.Second)); !ok || !probe {
		t.Fatal("circuit should let a probe through after the cooldown")
	}
	b.record("p", true, false, now.Add(breakerCooldown+time.Second))
	if ok, _ := b.allow("p", now.Add(breakerCooldown+2*time.Second)); !ok {
		t.Fatal("success must close the circuit")
	}
	if ok, _ := b.allow("q", now); !ok {
		t.Fatal("other providers are unaffected")
	}
}

// After the cooldown only one probe may test the provider at a time, so a lookup that was
// queued behind an outage does not let the whole herd hit the just-recovered provider at once.
func TestBreakerSingleProbeAfterCooldown(t *testing.T) {
	var b breaker
	now := time.Now()
	for i := 0; i < breakerFailures; i++ {
		b.allow("p", now)
		b.record("p", false, true, now)
	}
	t1 := now.Add(breakerCooldown + time.Second)
	if ok, probe := b.allow("p", t1); !ok || !probe {
		t.Fatal("the first caller after the cooldown must be the probe")
	}
	if ok, _ := b.allow("p", t1); ok {
		t.Fatal("only one probe may be in flight at a time")
	}
	b.record("p", true, true, t1)
	if ok, _ := b.allow("p", now.Add(breakerCooldown+2*time.Second)); ok {
		t.Fatal("a failed probe must re-open the circuit")
	}
	if ok, probe := b.allow("p", now.Add(2*breakerCooldown+2*time.Second)); !ok || !probe {
		t.Fatal("a fresh probe is allowed after the re-opened cooldown")
	}
}

// A closed circuit admits every call, not just one in-flight request per provider.
func TestBreakerAllowsConcurrentCallsWhileClosed(t *testing.T) {
	var b breaker
	now := time.Now()
	b.record("p", false, false, now)
	if ok, _ := b.allow("p", now); !ok {
		t.Fatal("first call on a closed circuit must be admitted")
	}
	if ok, _ := b.allow("p", now); !ok {
		t.Fatal("a closed circuit must admit concurrent calls")
	}
}

// A probe that ends without an outcome (skipped or cancelled) must not leave the provider
// permanently rejected.
func TestBreakerReleasedProbeDoesNotStick(t *testing.T) {
	var b breaker
	now := time.Now()
	for i := 0; i < breakerFailures; i++ {
		b.allow("p", now)
		b.record("p", false, true, now)
	}
	t1 := now.Add(breakerCooldown + time.Second)
	ok, probe := b.allow("p", t1)
	if !ok || !probe {
		t.Fatal("expected a probe after cooldown")
	}
	b.release("p", probe)
	if ok, probe := b.allow("p", t1); !ok || !probe {
		t.Fatal("a released probe must let the next caller probe")
	}
}

// A late result from a call admitted before the circuit opened must not change the breaker.
func TestBreakerIgnoresLateResultFromBeforeOpen(t *testing.T) {
	var b breaker
	now := time.Now()
	b.record("p", false, false, now) // create closed state
	if ok, _ := b.allow("p", now); !ok {
		t.Fatal("closed circuit must allow an in-flight call")
	}
	for i := 0; i < breakerFailures; i++ {
		b.allow("p", now)
		b.record("p", false, true, now)
	}
	// The earlier call now finishes with a success; the breaker must stay open.
	b.record("p", false, false, now)
	if ok, _ := b.allow("p", now.Add(time.Second)); ok {
		t.Fatal("a late success must not close an open circuit")
	}
}

// A lookup skipped by a provider (for example a UUID lookup on a name-only source) and a
// lookup whose provider is cancelled because another source won must release the half-open
// probe so it cannot stay open forever.
func TestSkippedAndCancelledCallsDoNotWedgeBreaker(t *testing.T) {
	p := &fakeProv{name: uniqueName(t, "skip-breaker"), id: 74}
	s := newSvc(t, 0, p)
	if r := s.Lookup(context.Background(), "alice", ""); r.Status != Found {
		t.Fatalf("first lookup: status %v", r.Status)
	}
	// Seed a tripped breaker whose cooldown has passed: the next call is the probe.
	s.br.m[p.name] = &bstate{fails: breakerFailures, until: time.Now().Add(-time.Second)}
	// fakeProv is not a UUIDProvider, so the call is skipped (errSkip) after allow() gave out the probe.
	s.Lookup(context.Background(), "00000000-0000-0000-0000-000000000000", "")
	if r := s.Lookup(context.Background(), "bob", ""); r.Status != Found {
		t.Fatalf("lookup after skipped probe was rejected by the breaker: status %v", r.Status)
	}

	// A slow second provider is in flight as the probe when the first one wins and cancels it.
	first := &fakeProv{name: uniqueName(t, "cancel-first"), id: 75, delay: 50 * time.Millisecond}
	second := &fakeProv{name: uniqueName(t, "cancel-second"), id: 76, delay: 10 * time.Second, err: skin.ErrNotFound}
	s2 := newSvc(t, 10*time.Millisecond, first, second)
	s2.br.m = map[string]*bstate{second.name: {fails: breakerFailures, until: time.Now().Add(-time.Second)}}
	if r := s2.Lookup(context.Background(), "carol", ""); r.Status != Found {
		t.Fatalf("race lookup: status %v", r.Status)
	}
	// The losing goroutine releases its probe asynchronously after cancellation.
	deadline := time.Now().Add(time.Second)
	for {
		ok, probe := s2.br.allow(second.name, time.Now())
		if ok {
			s2.br.release(second.name, probe)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("cancelled probe must not stay breaker-open")
		}
		time.Sleep(time.Millisecond)
	}
}
