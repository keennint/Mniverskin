package api

import (
	"net/http"
	"net/http/httptest"
	"skinapi/internal/service"
	"strings"
	"testing"

	"skinapi/internal/config"
)

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 1.2.3.4")
	if got := clientIP(config.Config{TrustProxy: true}, r); got != "1.2.3.4" {
		t.Fatalf("trusted proxy: got %q, want rightmost entry", got)
	}
	if got := clientIP(config.Config{TrustProxy: false}, r); got != "10.0.0.1" {
		t.Fatalf("untrusted: got %q, want remote host", got)
	}
	r.Header.Del("X-Forwarded-For")
	if got := clientIP(config.Config{TrustProxy: true}, r); got != "10.0.0.1" {
		t.Fatalf("no header: got %q", got)
	}
}

func TestApplyPlayerParams(t *testing.T) {
	s := &Server{}
	r := httptest.NewRequest("GET", "/bust/Notch?scale=1&@notch.scale=2&@jeb_.scale=3&@bad=1", nil)
	s.applyPlayerParams(r, "Notch")
	q := r.URL.Query()
	if q.Get("scale") != "2" || len(q) != 1 {
		t.Fatalf("Notch: %v", q)
	}
	r = httptest.NewRequest("GET", "/bust/Steve?scale=1&@notch.scale=2", nil)
	s.applyPlayerParams(r, "Steve")
	if q := r.URL.Query(); q.Get("scale") != "1" || len(q) != 1 {
		t.Fatalf("Steve: %v", q)
	}
}

func TestIndexForwardedProto(t *testing.T) {
	for _, trust := range []bool{true, false} {
		h := handlerCfg(t, config.Config{Providers: []string{"mojang"}, RateLimitPerMinute: 100, RenderConcurrency: 1, RenderMaxQueue: 4, TrustProxy: trust})
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = "example.com"
		r.Header.Set("Accept", "text/html")
		r.Header.Set("X-Forwarded-Proto", "https")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		body := rec.Body.String()
		has := contains(body, "https://example.com")
		if trust && !has {
			t.Fatal("trusted proxy: expected https origin")
		}
		if !trust && has {
			t.Fatal("untrusted: forwarded proto must be ignored")
		}
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }

func handlerCfg(t *testing.T, cfg config.Config) http.Handler {
	t.Helper()
	svc, err := service.New(cfg.Providers)
	if err != nil {
		t.Fatal(err)
	}
	return New(cfg, svc)
}
