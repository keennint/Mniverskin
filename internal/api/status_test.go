package api

import (
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"skinapi/internal/config"
	"skinapi/internal/metrics"
)

// Upstream error text (which contains the operator's configured source URLs)
// must stay hidden on public status endpoints; the operator's METRICS_TOKEN unlocks it.
func TestProvidersErrorTextGated(t *testing.T) {
	metrics.Reset()
	t.Cleanup(metrics.Reset)
	metrics.Observe("mojang", metrics.Failed, 10*time.Millisecond, errors.New("dial https://secret.internal:8080/x: refused"))
	h := handlerCfg(t, config.Config{Providers: []string{"mojang"}, RateLimitPerMinute: 100, RenderConcurrency: 1, RenderMaxQueue: 4, MetricsToken: "t9"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/providers", nil))
	if contains(rec.Body.String(), "secret.internal") {
		t.Fatal("upstream error text must be hidden without the token")
	}
	if !contains(rec.Body.String(), `"failed":1`) {
		t.Fatal("counts must stay visible without the token")
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/providers?token=t9", nil))
	if !contains(rec.Body.String(), "secret.internal") {
		t.Fatal("token must unlock the error text")
	}
}
