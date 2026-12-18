package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"skinapi/internal/skin"
)

// Get must retry ONLY >=500 (plus transport errors): 429, auth failures and 3xx answer
// at once. Do records the breaker per mapped class without retrying. Attempts are
// counted so a refactor cannot silently change how often an upstream is asked.
func TestGetAttemptsPerStatus(t *testing.T) {
	cases := []struct {
		code    int
		wantErr error
		wantTry int32
	}{
		{200, nil, 1},
		{204, skin.ErrNotFound, 1},
		{302, skin.ErrUnavailable, 1},
		{400, skin.ErrNotFound, 1},
		{401, skin.ErrUnavailable, 1},
		{404, skin.ErrNotFound, 1},
		{429, skin.ErrUnavailable, 1},
		{500, skin.ErrUnavailable, 2},
		{503, skin.ErrUnavailable, 2},
	}
	for _, tc := range cases {
		var tries atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tries.Add(1)
			w.WriteHeader(tc.code)
		}))
		c := New("test", 0, "")
		_, err := c.GetBytes(context.Background(), srv.URL, 1024)
		srv.Close()
		if tc.wantErr == nil {
			if err != nil {
				t.Fatalf("status %d: got %v, want nil", tc.code, err)
			}
		} else if !errors.Is(err, tc.wantErr) {
			t.Fatalf("status %d: got %v, want %v", tc.code, err, tc.wantErr)
		}
		if got := tries.Load(); got != tc.wantTry {
			t.Fatalf("status %d: %d attempts, want %d", tc.code, got, tc.wantTry)
		}
	}
}

func TestDoMapsStatusAndRecords(t *testing.T) {
	cases := []struct {
		code    int
		wantErr error
	}{
		{200, nil},
		{404, skin.ErrNotFound},
		{429, skin.ErrUnavailable},
		{500, skin.ErrUnavailable},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.code)
		}))
		c := New("test", 0, "")
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, nil)
		_, err := c.Do(req, 1024)
		srv.Close()
		if tc.wantErr == nil {
			if err != nil {
				t.Fatalf("status %d: got %v, want nil", tc.code, err)
			}
		} else if !errors.Is(err, tc.wantErr) {
			t.Fatalf("status %d: got %v, want %v", tc.code, err, tc.wantErr)
		}
	}
}
