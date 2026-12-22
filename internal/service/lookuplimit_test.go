package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"skinapi/internal/config"
)

// With the lookup budget exhausted, brand-new players are shed as Unavailable
// while already-known players keep answering from cache.
func TestLookupBudgetShedsNewPlayersOnly(t *testing.T) {
	known := &fakeProv{name: uniqueName(t, "budget-known"), id: 61}
	s := newSvc(t, 0, known)
	s.SetLookupLimits(1, 0) // 1 uncached lookup per minute, no concurrency cap
	ctx := context.Background()

	if r := s.Lookup(ctx, "alice", ""); r.Status != Found {
		t.Fatalf("first lookup should pass the budget: %v", r.Status)
	}
	// Budget spent: an unknown player is shed.
	if r := s.Lookup(ctx, "bob", ""); r.Status != Unavailable {
		t.Fatalf("second uncached lookup should be shed: %v", r.Status)
	}
	// The known player still answers (cache hit consumes no budget).
	if r := s.Lookup(ctx, "alice", ""); r.Status != Found {
		t.Fatalf("cache hit must not be shed: %v", r.Status)
	}
	// A cached MISS is also a cache hit: still fine.
	if r := s.Lookup(ctx, "bob", ""); r.Status != Unavailable {
		t.Fatalf("the shed result must be cached, not re-tried: %v", r.Status)
	}
}

// With a one-slot semaphore, a slow uncached lookup sheds concurrent ones.
func TestLookupConcurrencyShedsOverflow(t *testing.T) {
	slow := &fakeProv{name: uniqueName(t, "slot-slow"), id: 62, delay: 300 * time.Millisecond}
	s := newSvc(t, 0, slow)
	s.SetLookupLimits(0, 1) // unlimited budget, one lookup at a time

	var wg sync.WaitGroup
	statuses := make(chan Result, 2)
	for _, name := range []string{"carol", "dave"} {
		wg.Add(1)
		go func(n string) {
			defer wg.Done()
			statuses <- s.Lookup(context.Background(), n, "")
		}(name)
	}
	wg.Wait()
	close(statuses)

	found, shed := 0, 0
	for r := range statuses {
		switch r.Status {
		case Found:
			found++
		case Unavailable:
			shed++
		}
	}
	if found != 1 || shed != 1 {
		t.Fatalf("want exactly 1 found and 1 shed, got found=%d shed=%d", found, shed)
	}
}

// Production defaults come from config: sized for a busy deployment.
func TestFloodDefaults(t *testing.T) {
	for _, k := range []string{"GLOBAL_RATE_LIMIT_PER_MINUTE", "LOOKUP_BUDGET_PER_MINUTE", "LOOKUP_MAX_CONCURRENT", "MISS_TTL_SECONDS"} {
		t.Setenv(k, "") // empty is unparsable → envInt falls back to the default
	}
	c := config.Load()
	if c.GlobalRateLimitPerMinute != 24000 || c.LookupBudgetPerMinute != 450 || c.LookupMaxConcurrent != 64 {
		t.Fatalf("flood defaults: %+v", c)
	}
	if c.MissTTLSeconds != 300 {
		t.Fatalf("MISS_TTL default: %d", c.MissTTLSeconds)
	}
}
