package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skinapi/internal/skin"
)

func TestGetTreatsAuthFailuresAsUnavailable(t *testing.T) {
	for _, code := range []int{401, 403, 407, 408, 425} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		c := New("test", 0, "")
		_, err := c.GetBytes(context.Background(), srv.URL, 1024)
		srv.Close()
		if !errors.Is(err, skin.ErrUnavailable) {
			t.Fatalf("status %d: got %v, want ErrUnavailable", code, err)
		}
	}
}

func TestGetTreatsMissingAsNotFound(t *testing.T) {
	for _, code := range []int{204, 400, 404, 410, 422} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		c := New("test", 0, "")
		_, err := c.GetBytes(context.Background(), srv.URL, 1024)
		srv.Close()
		if !errors.Is(err, skin.ErrNotFound) {
			t.Fatalf("status %d: got %v, want ErrNotFound", code, err)
		}
	}
}

func TestSafeTextureURL(t *testing.T) {
	if _, err := SafeTextureURL("https://textures.minecraft.net/foo.png"); err != nil {
		t.Fatalf("expected ok: %v", err)
	}
	got, err := SafeTextureURL("http://auth.tlauncher.org/skin/fileservice/skins/skin_notch.png")
	if err != nil {
		t.Fatalf("expected ok: %v", err)
	}
	if !strings.HasPrefix(got, "https://") {
		t.Fatalf("http URL not upgraded: %s", got)
	}
}
