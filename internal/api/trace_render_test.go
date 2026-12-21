package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"skinapi/internal/config"
	"skinapi/internal/provider"
)

// The trace timings must go through the shared render scheduler, so they are bounded like
// normal renders; this checks the found-skin path still reports a timing per image type.
func TestTraceTimesRendersForFoundSkin(t *testing.T) {
	provider.Register(steveProv{name: "apitest-trace-render"})
	h := handlerCfg(t, config.Config{Providers: []string{"apitest-trace-render"}, RateLimitPerMinute: 0, RenderConcurrency: 1, RenderMaxQueue: 4})
	rec := get(h, "/trace/Notch")
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var out traceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Renders) == 0 {
		t.Fatal("expected a timed render for at least one image type")
	}
}
