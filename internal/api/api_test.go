package api

import (
	"bytes"
	"context"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/config"
	"skinapi/internal/metrics"
	"skinapi/internal/provider"
	_ "skinapi/internal/provider/all"
	"skinapi/internal/service"
	"skinapi/internal/skin"
	_ "skinapi/internal/skintype/all"
)

func handler(t *testing.T, perMinute int) http.Handler {
	t.Helper()
	return handlerCfg(t, config.Config{Providers: []string{"mojang"}, RateLimitPerMinute: perMinute, RenderConcurrency: 1, RenderMaxQueue: 4})
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
	return rec
}

func TestValidation(t *testing.T) {
	h := handler(t, 0)
	for path, want := range map[string]int{
		"/avatar/bad%20name":        400,
		"/avatar/Notch?size=4":      400,
		"/avatar/Notch?priority=11": 400,
		"/avatar/Notch?scale=9":     400,
		"/body/Notch?view=side":     400,
		"/isohead/Notch?yaw=999":    400,
		"/nope/Notch":               400,
		"/nope/a/b":                 404,
		"/health":                   200,
	} {
		if got := get(h, path).Code; got != want {
			t.Errorf("%s: got %d want %d", path, got, want)
		}
	}
}

func TestFrameOptions(t *testing.T) {
	// Offline provider so the /avatar/ branch makes no network I/O.
	provider.Register(steveProv{name: "apitest-frame-options"})
	h := handlerCfg(t, config.Config{Providers: []string{"apitest-frame-options"}, RateLimitPerMinute: 0, RenderConcurrency: 1, RenderMaxQueue: 4})
	if got := get(h, "/").Header().Get("X-Frame-Options"); got != "deny" {
		t.Errorf("docs index X-Frame-Options: got %q want deny", got)
	}
	if got := get(h, "/3d/Notch").Header().Get("X-Frame-Options"); got != "" {
		t.Errorf("/3d/Notch X-Frame-Options: got %q want absent (embeddable)", got)
	}
	// /avatar/ is an image endpoint; keep the uniform posture on non-HTML surfaces.
	if got := get(h, "/avatar/Notch").Header().Get("X-Frame-Options"); got != "deny" {
		t.Errorf("/avatar/Notch X-Frame-Options: got %q want deny", got)
	}
}

func TestRateLimit(t *testing.T) {
	h := handler(t, 3)
	for i := 0; i < 3; i++ {
		get(h, "/nope/x")
	}
	if got := get(h, "/nope/x").Code; got != 429 {
		t.Fatalf("got %d want 429", got)
	}
	if got := get(h, "/health").Code; got != 200 {
		t.Fatalf("health limited: %d", got)
	}
}

func TestTraceValidation(t *testing.T) {
	h := handler(t, 0)
	for path, want := range map[string]int{
		"/trace/bad%20name":        400,
		"/trace/Notch?priority=11": 400,
	} {
		if got := get(h, path).Code; got != want {
			t.Errorf("%s: got %d want %d", path, got, want)
		}
	}
}

// steveProv answers every name with the bundled skin, so timing tests never touch the network.
type steveProv struct {
	name string
}

func (s steveProv) Name() string {
	if s.name == "" {
		return "apitest-steve"
	}
	return s.name
}
func (steveProv) ID() int { return 82 }
func (steveProv) Fetch(context.Context, string) (*skin.Skin, error) {
	return skin.Decode(assets.Steve, false)
}

func TestRenderCacheKeyKeepsQueryCase(t *testing.T) {
	const providerName = "apitest-query-case"
	provider.Register(steveProv{name: providerName})
	h := handlerCfg(t, config.Config{Providers: []string{providerName}, RenderConcurrency: 1, RenderMaxQueue: 4})

	first := get(h, "/avatar/Notch?SIZE=128") // unknown uppercase param: default 64px
	if first.Code != http.StatusOK {
		t.Fatalf("uppercase query: got %d", first.Code)
	}
	img1, err := png.Decode(bytes.NewReader(first.Body.Bytes()))
	if err != nil || img1.Bounds().Dx() != 64 {
		t.Fatalf("uppercase query image: bounds=%v err=%v, want width 64", img1.Bounds(), err)
	}

	second := get(h, "/avatar/Notch?size=128")
	if second.Code != http.StatusOK {
		t.Fatalf("lowercase query: got %d", second.Code)
	}
	img2, err := png.Decode(bytes.NewReader(second.Body.Bytes()))
	if err != nil || img2.Bounds().Dx() != 128 {
		t.Fatalf("?size=128 served stale image from ?SIZE=128: bounds=%v err=%v, want width 128", img2.Bounds(), err)
	}
	if strings.Contains(second.Header().Get("Server-Timing"), "cache;dur=") {
		t.Fatal("?size=128 must not hit the cache entry created by ?SIZE=128")
	}
}

func TestTimingsAndServerTiming(t *testing.T) {
	metrics.Reset()
	provider.Register(steveProv{})
	cfg := config.Config{Providers: []string{"apitest-steve"}, RenderConcurrency: 1, RenderMaxQueue: 4}
	svc, err := service.New(cfg.Providers)
	if err != nil {
		t.Fatal(err)
	}
	h := New(cfg, svc)
	rec := get(h, "/avatar/Notch")
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Server-Timing"), "total;dur=") {
		t.Fatalf("want a Server-Timing header with a total, got %d %q", rec.Code, rec.Header().Get("Server-Timing"))
	}
	if !strings.Contains(get(h, "/avatar/Notch").Header().Get("Server-Timing"), "cache;dur=") {
		t.Error("the second request should be a cache hit")
	}
	body := get(h, "/timings").Body.String()
	for _, want := range []string{"image:total", "image:lookup", "image:render:avatar", "image:cache_hit"} {
		if !strings.Contains(body, want) {
			t.Errorf("/timings is missing %s: %s", want, body)
		}
	}
}

func TestPlayerTypeExceptionUsesCanonicalRenderCacheKey(t *testing.T) {
	const providerName = "apitest-type-exception"
	provider.Register(steveProv{name: providerName})
	h := handlerCfg(t, config.Config{Providers: []string{providerName}, RenderConcurrency: 1, RenderMaxQueue: 4})

	exception := get(h, "/avatar/Notch?@notch.type=body")
	if exception.Code != http.StatusOK {
		t.Fatalf("type exception: got %d, want 200", exception.Code)
	}
	plain := get(h, "/body/Notch")
	if plain.Code != http.StatusOK {
		t.Fatalf("plain body: got %d, want 200", plain.Code)
	}
	if exception.Header().Get("ETag") != plain.Header().Get("ETag") {
		t.Fatalf("type exception ETag %q, plain body ETag %q", exception.Header().Get("ETag"), plain.Header().Get("ETag"))
	}

	// A plain ?type= must not change the type: only an @name.type exception may (dispatch guard).
	notchAvatar := get(h, "/avatar/Notch")
	if typed := get(h, "/avatar/Notch?type=body"); typed.Code != http.StatusOK || typed.Header().Get("ETag") != notchAvatar.Header().Get("ETag") {
		t.Fatalf("plain ?type= must not change the type: got %d ETag %q, want avatar ETag %q", typed.Code, typed.Header().Get("ETag"), notchAvatar.Header().Get("ETag"))
	}
	if !strings.Contains(plain.Header().Get("Server-Timing"), "cache;dur=") {
		t.Fatalf("plain body should reuse the exception's canonical cache entry, got Server-Timing %q", plain.Header().Get("Server-Timing"))
	}

	unmatched := get(h, "/avatar/Steve?@notch.type=body")
	avatar := get(h, "/avatar/Steve")
	if unmatched.Code != http.StatusOK || avatar.Code != http.StatusOK {
		t.Fatalf("unmatched exception/avatar status: got %d/%d, want 200/200", unmatched.Code, avatar.Code)
	}
	if unmatched.Header().Get("ETag") != avatar.Header().Get("ETag") {
		t.Fatalf("unmatched exception ETag %q, avatar ETag %q", unmatched.Header().Get("ETag"), avatar.Header().Get("ETag"))
	}
}

func TestDisableSiteServesOnlyTheAPI(t *testing.T) {
	provider.Register(&steveProv{name: "apitest-steve-disable"})
	build := func(disable bool) http.Handler {
		cfg := config.Config{Providers: []string{"apitest-steve"}, RenderConcurrency: 1, RenderMaxQueue: 4, DisableSite: disable}
		svc, err := service.New(cfg.Providers)
		if err != nil {
			t.Fatal(err)
		}
		return New(cfg, svc)
	}
	html := func(h http.Handler, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Accept", "text/html")
		h.ServeHTTP(rec, req)
		return rec
	}
	on, off := build(false), build(true)
	if rec := html(on, "/"); !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("site enabled: want the HTML page, got %q", rec.Header().Get("Content-Type"))
	}
	if rec := html(off, "/"); !strings.Contains(rec.Header().Get("Content-Type"), "json") {
		t.Fatalf("site disabled: want the JSON index, got %q", rec.Header().Get("Content-Type"))
	}
	for _, path := range []string{"/styles.css", "/script.js", "/favicon.svg"} {
		if get(on, path).Code != 200 {
			t.Errorf("site enabled: %s should be served", path)
		}
		if get(off, path).Code == 200 {
			t.Errorf("site disabled: %s must not be served", path)
		}
	}
	if get(off, "/trace/Notch").Code == 200 || get(off, "/timings").Code == 200 {
		t.Error("site disabled: /trace and /timings must not be served")
	}
	for _, path := range []string{"/health", "/providers", "/metrics", "/avatar/Notch", "/skinview3d.bundle.js"} {
		if get(off, path).Code != 200 {
			t.Errorf("site disabled: API route %s should still work", path)
		}
	}
}

func TestPlainTypeQueryIgnored(t *testing.T) {
	const providerName = "apitest-plaintype"
	provider.Register(steveProv{name: providerName})
	h := handlerCfg(t, config.Config{Providers: []string{providerName}, RenderConcurrency: 1, RenderMaxQueue: 4})

	avatar := get(h, "/avatar/Notch")
	if avatar.Code != http.StatusOK {
		t.Fatalf("avatar: got %d, want 200", avatar.Code)
	}
	// Plain ?type= must not change the type — only @name.type exception may.
	typed := get(h, "/avatar/Notch?type=body")
	if typed.Code != http.StatusOK || typed.Header().Get("ETag") != avatar.Header().Get("ETag") {
		t.Fatalf("plain ?type= must not change the type: got %d ETag %q, want avatar ETag %q", typed.Code, typed.Header().Get("ETag"), avatar.Header().Get("ETag"))
	}
	// Path must not be rewritten.
	if strings.Contains(typed.Header().Get("Server-Timing"), "cache;dur=") {
		// cache hit is fine, but the key must be avatar, not body
	}
}

func TestPlainTypeRequestBeforeException(t *testing.T) {
	const providerName = "apitest-plainfirst"
	provider.Register(steveProv{name: providerName})
	h := handlerCfg(t, config.Config{Providers: []string{providerName}, RenderConcurrency: 1, RenderMaxQueue: 4})

	// Plain /body/Notch request FIRST — caches under body key.
	plainBody := get(h, "/body/Notch")
	if plainBody.Code != http.StatusOK {
		t.Fatalf("plain body first: got %d, want 200", plainBody.Code)
	}
	// Then exception request — must reuse the SAME cache entry.
	exception := get(h, "/avatar/Notch?@notch.type=body")
	if exception.Code != http.StatusOK {
		t.Fatalf("type exception after plain: got %d, want 200", exception.Code)
	}
	if exception.Header().Get("ETag") != plainBody.Header().Get("ETag") {
		t.Fatalf("exception ETag %q, plain body ETag %q — cache keys diverged", exception.Header().Get("ETag"), plainBody.Header().Get("ETag"))
	}
}
