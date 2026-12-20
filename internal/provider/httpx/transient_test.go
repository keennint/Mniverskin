package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"skinapi/internal/skin"
)

// Texture/Cape must treat unknown errors (canceled context, dropped connection)
// as transient ErrUnavailable, never ErrNotFound: a not-found is negative-cached
// for 120s, so a momentary outage would hide skins/cape that actually exist.
func TestTransientErrorsAreUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c := New("test", time.Second, "")
	if _, err := c.Texture(ctx, srv.URL+"/t.png", false); !errors.Is(err, skin.ErrUnavailable) {
		t.Fatalf("Texture on canceled context: got %v, want ErrUnavailable", err)
	}
	if _, err := c.Cape(ctx, srv.URL+"/c.png"); !errors.Is(err, skin.ErrUnavailable) {
		t.Fatalf("Cape on canceled context: got %v, want ErrUnavailable", err)
	}
}
