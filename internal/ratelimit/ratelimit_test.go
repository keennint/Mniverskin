package ratelimit

import (
	"sync"
	"testing"
	"time"
)

func TestAllowEnforcesLimitPerKey(t *testing.T) {
	l := New(3)
	for i := 0; i < 3; i++ {
		if !l.Allow("a") {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	if l.Allow("a") {
		t.Fatal("4th request for key a should be blocked")
	}
	if !l.Allow("b") {
		t.Fatal("key b has its own budget")
	}
}

func TestDisabledLimiterAllowsEverything(t *testing.T) {
	var nilLimiter *Limiter
	if !nilLimiter.Allow("x") {
		t.Fatal("nil limiter must allow")
	}
	l := New(0)
	for i := 0; i < 100; i++ {
		if !l.Allow("x") {
			t.Fatal("limit 0 means unlimited")
		}
	}
}

func TestWindowResetsAfterAMinute(t *testing.T) {
	l := New(1)
	if !l.Allow("a") || l.Allow("a") {
		t.Fatal("expected one allowed then blocked")
	}
	l.mu.Lock()
	l.hits["a"].start = time.Now().Add(-61 * time.Second)
	l.mu.Unlock()
	if !l.Allow("a") {
		t.Fatal("new window should allow again")
	}
}

func TestExpiredKeysAreSwept(t *testing.T) {
	l := New(5)
	l.Allow("old")
	l.mu.Lock()
	l.hits["old"].start = time.Now().Add(-2 * time.Minute)
	l.sweepA = time.Now().Add(-2 * time.Minute)
	l.mu.Unlock()
	l.Allow("new")
	l.mu.Lock()
	_, ok := l.hits["old"]
	l.mu.Unlock()
	if ok {
		t.Fatal("expired key should have been swept")
	}
}

func TestConcurrentAllowIsExact(t *testing.T) {
	l := New(50)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Allow("k") {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 50 {
		t.Fatalf("allowed %d, want 50", allowed)
	}
}
