package cache

import (
	"testing"
	"time"
)

// Get must behave exactly like the fresh half of GetStale: serve unexpired entries
// (and bump their recency), miss expired ones, and remove them once grace is over.
func TestGetFreshExpiredAndPastGrace(t *testing.T) {
	c := New[string](10, nil)
	c.SetGrace(250 * time.Millisecond)
	c.Set("k", "v", 20*time.Millisecond)
	if v, ok := c.Get("k"); !ok || v != "v" {
		t.Fatalf("fresh: got %q %v", v, ok)
	}
	time.Sleep(40 * time.Millisecond) // expired, inside the grace window
	if _, ok := c.Get("k"); ok {
		t.Fatal("expired: Get must miss")
	}
	if v, _, ok := c.GetStale("k"); !ok || v != "v" {
		t.Fatal("expired: GetStale must still serve within grace")
	}
	time.Sleep(300 * time.Millisecond) // past grace
	if _, _, ok := c.GetStale("k"); ok {
		t.Fatal("past grace: GetStale must drop the entry")
	}
	if _, ok := c.Get("k"); ok {
		t.Fatal("past grace: Get must miss")
	}
}
