package service

import (
	"context"
	"testing"
	"time"

	"skinapi/internal/skin"
)

func TestTraceReportsEachProvider(t *testing.T) {
	miss := &fakeProv{name: "tr-miss", id: 41, err: skin.ErrNotFound}
	hit := &fakeProv{name: "tr-hit", id: 42}
	late := &fakeProv{name: "tr-late", id: 43}
	s := newSvc(t, 0, miss, hit, late)
	r, sk := s.Trace(context.Background(), "carol", "")
	if sk == nil || r.Status != "found" || r.Source != "tr-hit" || r.CacheState != "miss" {
		t.Fatalf("unexpected trace: %+v", r)
	}
	got := map[string]TraceEvent{}
	for _, e := range r.Events {
		got[e.Provider] = e
	}
	if got["tr-miss"].Outcome != "not_found" {
		t.Errorf("miss outcome = %q", got["tr-miss"].Outcome)
	}
	if e := got["tr-hit"]; e.Outcome != "found" || !e.Winner {
		t.Errorf("hit event = %+v", e)
	}
	if len(r.Order) != 3 || len(r.Events) != 3 {
		t.Errorf("want 3 providers in order and events, got %v / %d", r.Order, len(r.Events))
	}
}

func TestTraceBypassesAndDoesNotFillCache(t *testing.T) {
	p := &fakeProv{name: "tr-nocache", id: 44}
	s := newSvc(t, 0, p)
	_, _ = s.Trace(context.Background(), "dave", "")
	if _, _, ok := s.cache.GetStale("dave:" + orderKey(s.order)); ok {
		t.Fatal("a trace must not store its result")
	}
	s.Lookup(context.Background(), "dave", "")
	time.Sleep(10 * time.Millisecond)
	before := p.calls.Load()
	r, _ := s.Trace(context.Background(), "dave", "")
	if r.CacheState != "fresh" || p.calls.Load() != before+1 {
		t.Fatalf("trace must report the cache state and still ask the provider: %+v calls %d->%d", r, before, p.calls.Load())
	}
}
