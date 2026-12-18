package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"skinapi/internal/config"
	"skinapi/internal/provider"
	"skinapi/internal/skin"
)

// fakes make the trace slot testable without network: one answers at once,
// one blocks until released, so the slot is observably held and freed.
type fakeProv struct {
	name  string
	fetch func(ctx context.Context, player string) (*skin.Skin, error)
}

func (f fakeProv) Name() string { return f.name }
func (f fakeProv) ID() int      { return 9 }
func (f fakeProv) Fetch(ctx context.Context, player string) (*skin.Skin, error) {
	return f.fetch(ctx, player)
}

// Traces must not 503 merely because Config was hand-built without TRACE_CONCURRENCY:
// the default slot capacity applies (regression guard for the per-server traceSlots).
func TestTraceServesWithUnsetConcurrency(t *testing.T) {
	provider.Register(fakeProv{name: "slotfake", fetch: func(context.Context, string) (*skin.Skin, error) {
		return nil, skin.ErrNotFound
	}})
	h := handlerCfg(t, config.Config{Providers: []string{"slotfake"}, RateLimitPerMinute: 100, RenderConcurrency: 1, RenderMaxQueue: 4})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/trace/Notch", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("trace with unset TraceConcurrency: got %d, want 200", rec.Code)
	}
}

func TestTraceConcurrencyLimitEnforced(t *testing.T) {
	acquired := make(chan struct{})
	release := make(chan struct{})
	var closed sync.Once
	releaseSlot := func() { closed.Do(func() { close(release) }) }
	defer releaseSlot() // if an assertion below fails, the held slot still frees and the goroutine cannot park
	done := make(chan struct{})
	provider.Register(fakeProv{name: "slotfake2", fetch: func(context.Context, string) (*skin.Skin, error) {
		close(acquired)
		<-release
		return nil, skin.ErrNotFound
	}})
	h := handlerCfg(t, config.Config{Providers: []string{"slotfake2"}, TraceConcurrency: 1, RateLimitPerMinute: 100, RenderConcurrency: 1, RenderMaxQueue: 4})
	go func() {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/trace/Notch", nil))
		close(done)
	}()
	<-acquired // the one slot is held
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/trace/Notch", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("second concurrent trace: got %d, want 503", rec.Code)
	}
	releaseSlot()
	<-done
}
