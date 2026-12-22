package service

import (
	"fmt"
	"image"
	"testing"
	"time"

	_ "skinapi/internal/provider/all"
	"skinapi/internal/skin"
)

func TestOrder(t *testing.T) {
	s, err := New([]string{"mojang", "elyby", "skmedix", "tlauncher", "drasl", "blessingskin", "littleskin"})
	if err != nil {
		t.Fatal(err)
	}
	o, ok := s.Order("23")
	if !ok || len(o) != 7 || o[0].Name() != "elyby" || o[1].Name() != "tlauncher" || o[2].Name() != "mojang" {
		t.Fatalf("bad order %v %v", o, ok)
	}
	for _, bad := range []string{"11", "9", "a"} {
		if _, ok := s.Order(bad); ok {
			t.Errorf("%q should be invalid", bad)
		}
	}
}

func TestResultCost(t *testing.T) {
	if c := resultCost(Result{Status: NotFound}); c < 1024 {
		t.Fatalf("not-found cost=%d", c)
	}
	small := &skin.Skin{PNG: make([]byte, 512), Image: image.NewNRGBA(image.Rect(0, 0, 64, 64))}
	if c := resultCost(Result{Status: Found, Skin: small}); c < 16*1024 {
		t.Fatalf("64x64 cost too small: %d", c)
	}
	hd := &skin.Skin{PNG: make([]byte, 128*1024), Image: image.NewNRGBA(image.Rect(0, 0, 1024, 512))}
	c := resultCost(Result{Status: Found, Skin: hd})
	if c < 2*1024*1024 || c > 8*1024*1024 {
		t.Fatalf("hd cost=%d", c)
	}
}

func TestResultCacheByteBudget(t *testing.T) {
	rc := newResultCache(32 << 20)
	for i := 0; i < 20; i++ {
		sk := &skin.Skin{PNG: make([]byte, 128*1024), Image: image.NewNRGBA(image.Rect(0, 0, 1024, 512)), K: 16}
		rc.Set(fmt.Sprintf("k%d", i), Result{Status: Found, Skin: sk}, time.Minute)
	}
	present := 0
	for i := 0; i < 20; i++ {
		if _, ok := rc.Get(fmt.Sprintf("k%d", i)); ok {
			present++
		}
	}
	if present == 20 {
		t.Fatalf("expected byte budget to evict some entries")
	}
	if _, ok := rc.Get("k19"); !ok {
		t.Fatalf("newest HD entry should remain")
	}
}

func TestNewDedupesRepeatedProviders(t *testing.T) {
	s, err := New([]string{"mojang", "mojang"})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.order) != 1 {
		t.Fatalf("PROVIDERS mojang,mojang: kept %d entries, want 1", len(s.order))
	}
}

func TestLookupKeyNormalizesUUIDAndCase(t *testing.T) {
	s, err := New([]string{"mojang"})
	if err != nil {
		t.Fatal(err)
	}
	plain := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, in := range []string{"AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA", plain} {
		player, key := lookupKey(in, s.order)
		if player != plain || key != plain+":1" {
			t.Errorf("lookupKey(%q) = (%q, %q), want (%q, %q)", in, player, key, plain, plain+":1")
		}
	}
	if _, key := lookupKey("PlAyEr", s.order); key != "player:1" {
		t.Errorf("lookupKey name key = %q, want player:1", key)
	}
}
