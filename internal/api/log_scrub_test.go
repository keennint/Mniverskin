package api

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"skinapi/internal/config"
)

// accessLog must never write the METRICS_TOKEN value (?token= form, README) into
// logs, in any key encoding.
func TestAccessLogScrubsToken(t *testing.T) {
	buf := new(bytes.Buffer)
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	h := handlerCfg(t, config.Config{Providers: []string{"mojang"}, RateLimitPerMinute: 100, RenderConcurrency: 1, RenderMaxQueue: 4})
	get(h, "/providers?foo=1&token=secret123")
	if strings.Contains(buf.String(), "secret123") {
		t.Fatalf("token leaked into access log: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "foo=1") {
		t.Fatalf("surviving params on the scrub path must stay logged: %s", buf.String())
	}
	buf.Reset()
	get(h, "/providers?to%6Ben=secret123") // percent-encoded key still authenticates
	if strings.Contains(buf.String(), "secret123") {
		t.Fatalf("encoded token key leaked into access log: %s", buf.String())
	}
	buf.Reset()
	get(h, "/providers?foo=bar")
	if !strings.Contains(buf.String(), "foo=bar") {
		t.Fatalf("ordinary query params must stay logged: %s", buf.String())
	}
}
