package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/config"
	"skinapi/internal/provider"
	"skinapi/internal/service"
	"skinapi/internal/skin"
)

// capeProv has a cape (a 64x64 PNG is a valid cape size) for "caped" and none for anyone else.
type capeProv struct {
	name string
}

func (c capeProv) Name() string {
	if c.name == "" {
		return "apitest-cape"
	}
	return c.name
}
func (capeProv) ID() int { return 81 }
func (capeProv) Fetch(context.Context, string) (*skin.Skin, error) {
	return nil, skin.ErrNotFound
}
func (capeProv) FetchCape(_ context.Context, p string) ([]byte, error) {
	if p == "caped" {
		return assets.Steve, nil
	}
	if p == "badcape" {
		// An implausible cape (8x8, under ValidCape's 22x17 minimum) must 404
		// before any decode/render, not render garbage.
		var b bytes.Buffer
		png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 8, 8)))
		return b.Bytes(), nil
	}
	return nil, skin.ErrNotFound
}

func capeHandler(t *testing.T) http.Handler {
	t.Helper()
	name := fmt.Sprintf("apitest-cape-%s", t.Name())
	p := capeProv{name: name}
	provider.Register(p)
	cfg := config.Config{Providers: []string{p.Name()}, RateLimitPerMinute: 0, RenderConcurrency: 1, RenderMaxQueue: 4}
	svc, err := service.New(cfg.Providers)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, svc)
}

func TestCapeEndpoints(t *testing.T) {
	h := capeHandler(t)

	rec := get(h, "/cape/caped")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || !bytes.Equal(rec.Body.Bytes(), assets.Steve) {
		t.Fatalf("/cape/caped: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if get(h, "/cape/caped.png").Code != 200 {
		t.Error(".png suffix should work")
	}
	if got := get(h, "/cape/nobody").Code; got != 404 {
		t.Errorf("no cape: %d", got)
	}
	if got := get(h, "/cape/bad%20name").Code; got != 400 {
		t.Errorf("bad name: %d", got)
	}

	rec = get(h, "/capefront/caped/160")
	if rec.Code != 200 {
		t.Fatalf("capefront: %d", rec.Code)
	}
	img, err := png.Decode(rec.Body)
	if err != nil || img.Bounds().Dy() != 160 || img.Bounds().Dx() != 100 {
		t.Fatalf("capefront should be 100x160, got %v %v", img.Bounds(), err)
	}
	if got := get(h, "/capefront/caped/4").Code; got != 400 {
		t.Errorf("size 4: %d", got)
	}
	if rec := get(h, "/capefront/badcape/160"); rec.Code != 404 || !strings.Contains(rec.Body.String(), "No cape.") {
		t.Errorf("implausible cape: %d %q", rec.Code, rec.Body.String())
	}
}

func TestCapeFrontPlayerParamSize(t *testing.T) {
	h := capeHandler(t)
	// Param names are case-sensitive, so ?SIZE=100 is ignored and renders the
	// default 160px; it must not poison the cache key for ?size=100.
	upper := get(h, "/capefront/caped?SIZE=100")
	var uimg image.Image
	var uerr error
	if upper.Code == http.StatusOK {
		uimg, uerr = png.Decode(bytes.NewReader(upper.Body.Bytes()))
	}
	if upper.Code != http.StatusOK || uerr != nil || uimg.Bounds().Dy() != 160 {
		t.Fatalf("?SIZE=100 should render the default 160px, got code=%d bounds=%v err=%v", upper.Code, uimg, uerr)
	}
	exc := get(h, "/capefront/caped?@caped.size=100")
	if exc.Code != http.StatusOK {
		t.Fatalf("capefront with player param: got %d", exc.Code)
	}
	img, err := png.Decode(bytes.NewReader(exc.Body.Bytes()))
	if err != nil || img.Bounds().Dy() != 100 {
		t.Fatalf("capefront with @param size=100: bounds=%v err=%v, want height 100", img.Bounds(), err)
	}
	plain := get(h, "/capefront/caped?size=100")
	if plain.Code != http.StatusOK || plain.Header().Get("ETag") != exc.Header().Get("ETag") {
		t.Fatalf("plain size=100 should match the player-param render: code=%d etag=%q want %q",
			plain.Code, plain.Header().Get("ETag"), exc.Header().Get("ETag"))
	}
}

func TestProvidersAndMetrics(t *testing.T) {
	h := capeHandler(t)
	get(h, "/cape/caped") // makes the provider show up in the stats

	rec := get(h, "/providers")
	var out struct {
		Providers []struct {
			Name     string `json:"name"`
			Priority int    `json:"priority"`
			Cape     bool   `json:"cape"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Providers) < 7 {
		t.Fatalf("/providers: %v %s", err, rec.Body.String())
	}
	name := fmt.Sprintf("apitest-cape-%s", t.Name())
	found := false
	for _, p := range out.Providers {
		if p.Name == name && p.Priority == 81 && p.Cape {
			found = true
		}
	}
	if !found {
		t.Errorf("%s missing or without cape flag", name)
	}

	m := get(h, "/metrics")
	if m.Code != 200 || !strings.Contains(m.Body.String(), fmt.Sprintf(`skinapi_provider_requests_total{provider="%s",result="found"}`, name)) {
		t.Fatalf("/metrics: %d %s", m.Code, m.Body.String())
	}
}

// Iso 3D renders draw the player's cape; cape=0 removes it and a missing cape
// degrades to the plain skin render.
func TestIsoCapeWiring(t *testing.T) {
	h := capeHandler(t)

	caped := get(h, "/isobody/caped")
	if caped.Code != http.StatusOK {
		t.Fatalf("/isobody/caped: %d", caped.Code)
	}
	noCape := get(h, "/isobody/caped?cape=0")
	if noCape.Code != http.StatusOK {
		t.Fatalf("/isobody/caped?cape=0: %d", noCape.Code)
	}
	plain := get(h, "/isobody/nobody")
	if plain.Code != http.StatusOK {
		t.Fatalf("/isobody/nobody: %d", plain.Code)
	}
	// All players get the default skin here, so cape=0 on a caped player must be
	// byte-identical to a player without a cape.
	if !bytes.Equal(noCape.Body.Bytes(), plain.Body.Bytes()) {
		t.Fatal("cape=0 must equal the skin-only render")
	}
	if bytes.Equal(caped.Body.Bytes(), plain.Body.Bytes()) {
		t.Fatal("cape must change the render")
	}
}

type flakyCapeProv struct {
	name string
	fail atomic.Bool
}

func (p *flakyCapeProv) Name() string            { return p.name }
func (*flakyCapeProv) ID() int                   { return 83 }
func (*flakyCapeProv) Fetch(context.Context, string) (*skin.Skin, error) {
	return skin.Decode(assets.Steve, false)
}
func (p *flakyCapeProv) FetchCape(context.Context, string) ([]byte, error) {
	if p.fail.Load() {
		return nil, skin.ErrUnavailable
	}
	return assets.Steve, nil
}

func TestIsoCapeOutageDegradesAndDoesNotCache(t *testing.T) {
	p := &flakyCapeProv{name: "apitest-flaky-cape"}
	p.fail.Store(true)
	provider.Register(p)
	cfg := config.Config{Providers: []string{p.name}, RateLimitPerMinute: 0, RenderConcurrency: 1, RenderMaxQueue: 4}
	svc, err := service.New(cfg.Providers)
	if err != nil {
		t.Fatal(err)
	}
	h := New(cfg, svc)

	first := get(h, "/isobody/caped")
	if first.Code != http.StatusOK {
		t.Fatalf("outage render: got %d, want 200", first.Code)
	}
	if got := first.Header().Get("Cache-Control"); got != cacheControl(true) {
		t.Fatalf("cape outage must mark the render degraded, got Cache-Control %q", got)
	}
	second := get(h, "/isobody/caped")
	if strings.Contains(second.Header().Get("Server-Timing"), "cache;dur=") {
		t.Fatal("capless render during a cape outage was cached")
	}

	// Once the cape is available again, a fresh player's caped render caches normally.
	p.fail.Store(false)
	live := get(h, "/isobody/capedfresh")
	if live.Code != http.StatusOK || live.Header().Get("Cache-Control") != cacheControl(false) {
		t.Fatalf("healthy caped render: code=%d Cache-Control=%q", live.Code, live.Header().Get("Cache-Control"))
	}
	again := get(h, "/isobody/capedfresh")
	if !strings.Contains(again.Header().Get("Server-Timing"), "cache;dur=") {
		t.Fatal("healthy caped render should be cached")
	}
}
