package service

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"skinapi/internal/assets"
	"skinapi/internal/diskcache"
	"skinapi/internal/provider"
	"skinapi/internal/skin"
)

// fakeProv answers after delay with err or a skin. Registered once per test under a unique name.
type fakeProv struct {
	name      string
	id        int
	delay     time.Duration
	err       error
	cape      []byte
	calls     atomic.Int32
	capeCalls atomic.Int32
	fail      atomic.Bool // when set, answers with an outage
}

func (f *fakeProv) Name() string { return f.name }
func (f *fakeProv) ID() int      { return f.id }
func (f *fakeProv) Fetch(ctx context.Context, _ string) (*skin.Skin, error) {
	f.calls.Add(1)
	select {
	case <-time.After(f.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if f.fail.Load() {
		return nil, skin.ErrUnavailable
	}
	if f.err != nil {
		return nil, f.err
	}
	return skin.Decode(assets.Steve, false)
}
func (f *fakeProv) FetchCape(context.Context, string) ([]byte, error) {
	f.capeCalls.Add(1)
	if f.cape == nil {
		return nil, skin.ErrNotFound
	}
	return f.cape, nil
}

func newSvcErr(stagger time.Duration, ps ...*fakeProv) (*Service, error) {
	var names []string
	for _, p := range ps {
		provider.Register(p)
		names = append(names, p.name)
	}
	s, err := New(names)
	if err != nil {
		return nil, err
	}
	s.SetStagger(stagger)
	return s, nil
}

func newSvc(t *testing.T, stagger time.Duration, ps ...*fakeProv) *Service {
	t.Helper()
	s, err := newSvcErr(stagger, ps...)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// uniqueName generates a unique provider name for test isolation.
func uniqueName(t *testing.T, base string) string {
	return fmt.Sprintf("%s-%s", base, t.Name())
}

func TestPriorityWinsOverSpeed(t *testing.T) {
	slowFirst := &fakeProv{name: uniqueName(t, "t1-slow"), id: 11, delay: 150 * time.Millisecond}
	fastSecond := &fakeProv{name: uniqueName(t, "t1-fast"), id: 12}
	s := newSvc(t, 20*time.Millisecond, slowFirst, fastSecond)
	r := s.Lookup(context.Background(), "alice", "")
	if r.Status != Found || r.Skin.Source != slowFirst.name {
		t.Fatalf("the first provider in order must win even when slower, got %v %+v", r.Status, r.Skin)
	}
}

func TestMissStartsNextProviderAtOnce(t *testing.T) {
	miss := &fakeProv{name: uniqueName(t, "t2-miss"), id: 21, err: skin.ErrNotFound}
	hit := &fakeProv{name: uniqueName(t, "t2-hit"), id: 22}
	s := newSvc(t, 5*time.Second, miss, hit) // the stagger must not be waited out
	start := time.Now()
	r := s.Lookup(context.Background(), "bob", "")
	if r.Status != Found || r.Skin.Source != hit.name {
		t.Fatalf("got %v", r.Status)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("a not-found answer should start the next provider immediately, took %v", time.Since(start))
	}
}

func TestStaggerAsksSlowProviderAndNextTogether(t *testing.T) {
	slow := &fakeProv{name: uniqueName(t, "t3-slow"), id: 31, delay: 600 * time.Millisecond, err: skin.ErrNotFound}
	hit := &fakeProv{name: uniqueName(t, "t3-hit"), id: 32}
	s := newSvc(t, 30*time.Millisecond, slow, hit)
	s.Lookup(context.Background(), "carol", "")
	if hit.calls.Load() != 1 {
		t.Fatalf("second provider should have been asked after the stagger")
	}
}

// TestStaggerOverlapsSlowProviders verifies the stagger starts the next provider while
// the previous slow provider is still in flight, instead of serially summing their delays.
func TestStaggerOverlapsSlowProviders(t *testing.T) {
	slow1 := &fakeProv{name: uniqueName(t, "t3b-slow1"), id: 33, delay: 200 * time.Millisecond, err: skin.ErrNotFound}
	slow2 := &fakeProv{name: uniqueName(t, "t3b-slow2"), id: 34, delay: 200 * time.Millisecond, err: skin.ErrNotFound}
	hit := &fakeProv{name: uniqueName(t, "t3b-hit"), id: 35}
	s := newSvc(t, 20*time.Millisecond, slow1, slow2, hit)
	start := time.Now()
	r := s.Lookup(context.Background(), "carol2", "")
	elapsed := time.Since(start)
	if r.Status != Found || r.Skin.Source != hit.name || hit.calls.Load() != 1 {
		t.Fatalf("got status=%v source=%v calls=%d", r.Status, r.Skin, hit.calls.Load())
	}
	// Overlapping takes about slow1's delay (~200ms); serial would take ~400ms.
	if elapsed > 320*time.Millisecond {
		t.Fatalf("slow providers were serialized: elapsed %v, want < 320ms", elapsed)
	}
}

func TestAllMissIsNotFound_OutageIsUnavailable(t *testing.T) {
	a := &fakeProv{name: uniqueName(t, "t4-a"), id: 41, err: skin.ErrNotFound}
	b := &fakeProv{name: uniqueName(t, "t4-b"), id: 42, err: skin.ErrNotFound}
	s := newSvc(t, 0, a, b)
	if r := s.Lookup(context.Background(), "dave", ""); r.Status != NotFound {
		t.Fatalf("want NotFound, got %v", r.Status)
	}
	b.err = errors.New("boom")
	if r := s.Lookup(context.Background(), "erin", ""); r.Status != Unavailable {
		t.Fatalf("want Unavailable, got %v", r.Status)
	}
}

func TestCapeLookup(t *testing.T) {
	with := &fakeProv{name: uniqueName(t, "t5-cape"), id: 51, cape: []byte("PNG")}
	without := &fakeProv{name: uniqueName(t, "t5-none"), id: 52}
	s := newSvc(t, 0, without, with)
	r := s.LookupCape(context.Background(), "frank", "")
	if r.Status != Found || string(r.Cape) != "PNG" {
		t.Fatalf("cape: %+v", r)
	}
	if r := s.LookupCape(context.Background(), "tid:5", ""); r.Status != NotFound {
		t.Fatalf("tid has no cape, got %v", r.Status)
	}
}

func TestCapeAndSkinKeysDoNotCollide(t *testing.T) {
	const id = 53
	p := &fakeProv{name: uniqueName(t, "t5-key"), id: id, cape: []byte("PNG")}
	s := newSvc(t, 0, p)
	ctx := context.Background()

	// A cached cape for "foo" must not answer a skin lookup for player "cape:foo".
	if r := s.LookupCape(ctx, "foo", ""); r.Status != Found || string(r.Cape) != "PNG" {
		t.Fatalf("cape lookup: %+v", r)
	}
	r := s.Lookup(ctx, "cape:foo", "")
	if r.Status != Found || r.Skin == nil {
		t.Fatalf("skin lookup for cape:foo must not reuse the cape entry, got %+v", r)
	}

	// The reverse order: a cached skin for "cape:bar" must not answer a cape lookup for "bar".
	if r := s.Lookup(ctx, "cape:bar", ""); r.Status != Found || r.Skin == nil {
		t.Fatalf("skin lookup: %+v", r)
	}
	if r := s.LookupCape(ctx, "bar", ""); r.Status != Found || string(r.Cape) != "PNG" {
		t.Fatalf("cape lookup after caching skin for cape:bar: %+v", r)
	}

	dir := t.TempDir()
	disk, err := diskcache.Open(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	p2 := &fakeProv{name: uniqueName(t, "t5-disk"), id: id, cape: []byte("PNG")}
	s2 := newSvc(t, 0, p2)
	s2.SetDisk(disk)
	if r := s2.LookupCape(ctx, "diskfoo", ""); r.Status != Found {
		t.Fatalf("disk cape lookup: %+v", r)
	}
	if _, _, ok := disk.Get("cape:diskfoo:53"); ok {
		t.Fatal("cape entry stored under the legacy colliding key")
	}
	if _, _, ok := disk.Get(capeKeyPrefix + "diskfoo:53"); !ok {
		t.Fatal("cape entry not stored under the collision-proof key")
	}
	// A fresh service must read the stored cape back from disk without re-querying.
	s3, err := New([]string{p2.name})
	if err != nil {
		t.Fatal(err)
	}
	s3.SetDisk(disk)
	if r := s3.LookupCape(ctx, "diskfoo", ""); r.Status != Found || string(r.Cape) != "PNG" || p2.capeCalls.Load() != 1 {
		t.Fatalf("stored cape after restart: %+v cape calls=%d", r, p2.capeCalls.Load())
	}
}

func TestLegacyDiskEntryIgnored(t *testing.T) {
	const id = 54
	dir := t.TempDir()
	disk, err := diskcache.Open(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Pre-fix entries used magic 'B' and the old "cape:<player>:<order>" key.
	legacy := append([]byte{'B', byte(Found), 0, 0}, assets.Steve...)
	if err := disk.Set("cape:foo:54", legacy); err != nil {
		t.Fatal(err)
	}
	p := &fakeProv{name: uniqueName(t, "t5-legacy"), id: id, cape: []byte("PNG")}
	s := newSvc(t, 0, p)
	s.SetDisk(disk)
	ctx := context.Background()

	if r := s.LookupCape(ctx, "foo", ""); r.Status != Found || string(r.Cape) != "PNG" {
		t.Fatalf("legacy disk entry reused for cape lookup: %+v", r)
	}
	r := s.Lookup(ctx, "cape:foo", "")
	if r.Status != Found || r.Skin == nil || r.Skin.Source != p.name || p.calls.Load() != 1 {
		t.Fatalf("legacy disk entry reused for skin lookup: %+v calls=%d", r, p.calls.Load())
	}
}

func TestDiskCacheSurvivesRestartAndServesStale(t *testing.T) {
	dir := t.TempDir()
	disk, err := diskcache.Open(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeProv{name: uniqueName(t, "t6"), id: 61}
	s := newSvc(t, 0, p)
	s.SetDisk(disk)
	if r := s.Lookup(context.Background(), "gina", ""); r.Status != Found {
		t.Fatal("first lookup")
	}
	if p.calls.Load() != 1 {
		t.Fatalf("calls = %d", p.calls.Load())
	}

	// A new service (a restart) answers from disk without asking the provider.
	// Use a fresh provider with the same ID so the disk cache key matches.
	p2 := &fakeProv{name: uniqueName(t, "t6-2"), id: 61}
	s2 := newSvc(t, 0, p2)
	s2.SetDisk(disk)
	r := s2.Lookup(context.Background(), "gina", "")
	if r.Status != Found || r.Skin.Source != p.name || p2.calls.Load() != 0 {
		t.Fatalf("restart: status=%v calls=%d", r.Status, p2.calls.Load())
	}

	// An old entry plus a source outage still answers with the old skin.
	for _, key := range []string{"gina:61"} {
		data, _, _ := disk.Get(key)
		old := time.Now().Add(-2 * time.Hour)
		disk.Set(key, data)
		touch(t, dir, old)
	}
	p3 := &fakeProv{name: uniqueName(t, "t6-3"), id: 61}
	p3.fail.Store(true)
	s3 := newSvc(t, 0, p3)
	s3.SetDisk(disk)
	if r := s3.Lookup(context.Background(), "gina", ""); r.Status != Found {
		t.Fatalf("stale copy should answer during an outage, got %v", r.Status)
	}
}
