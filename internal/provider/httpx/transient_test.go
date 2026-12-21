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
	// Canceled context fails the fetch before any network I/O, so the URL
	// is never dialed — a dead httptest server here was just fixture noise.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c := New("test", time.Second, "")
	if _, err := c.Texture(ctx, "http://no-such-host.invalid/t.png", false); !errors.Is(err, skin.ErrUnavailable) {
		t.Fatalf("Texture on canceled context: got %v, want ErrUnavailable", err)
	}
	if _, err := c.Cape(ctx, "http://no-such-host.invalid/c.png"); !errors.Is(err, skin.ErrUnavailable) {
		t.Fatalf("Cape on canceled context: got %v, want ErrUnavailable", err)
	}
}

// Oversize must stay ErrTooLarge for both Texture and Cape: it maps to
// unavailable (short TTL), not "no skin" (negative-cached 120s), and cape
// callers use ErrTooLarge as the trigger to fall back to the next source.
func TestOversizedPassthrough(t *testing.T) {
	c := New("test", time.Second, "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, skin.MaxTextureBytes+1))
	}))
	defer srv.Close()

	ctx := context.Background()
	if _, err := c.Texture(ctx, srv.URL+"/t.png", false); !errors.Is(err, skin.ErrTooLarge) {
		t.Fatalf("Texture oversized: got %v, want ErrTooLarge", err)
	}
	if _, err := c.Cape(ctx, srv.URL+"/c.png"); !errors.Is(err, skin.ErrTooLarge) {
		t.Fatalf("Cape oversized: got %v, want ErrTooLarge", err)
	}
}
