package service

import (
	"context"
	"testing"
	"time"

	_ "skinapi/internal/provider/all"
)

// A panic in q must be recovered as Unavailable, with the inflight entry deleted
// and c.done closed, so waiters (and later calls for the same key) never hang.
func TestPanicInLookupIsUnavailableAndUnblocks(t *testing.T) {
	s, err := New([]string{"mojang"})
	if err != nil {
		t.Fatal(err)
	}

	first := make(chan Result, 1)
	go func() {
		first <- s.do(context.Background(), "panic-key", func(context.Context) (Result, bool) {
			panic("lookup exploded")
		})
	}()
	select {
	case r := <-first:
		if r.Status != Unavailable {
			t.Fatalf("panic should be Unavailable, got %v", r.Status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("panicking lookup never returned: inflight entry leaked")
	}

	s.mu.Lock()
	n := len(s.inflight)
	s.mu.Unlock()
	if n != 0 {
		t.Fatalf("inflight not cleared: %d entries", n)
	}

	// The panic result must be cached (unavailableTTL), so this returns the cached
	// Unavailable instead of the q below's NotFound — and returns at all.
	second := make(chan Result, 1)
	go func() {
		second <- s.do(context.Background(), "panic-key", func(context.Context) (Result, bool) {
			return Result{Status: NotFound}, false
		})
	}()
	select {
	case r := <-second:
		if r.Status != Unavailable {
			t.Fatalf("panic result not cached, got %v", r.Status)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("second lookup blocked on the dead inflight entry")
	}
}
