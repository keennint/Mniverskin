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

// Get retries on 429 (rate limit) and >=500 (server errors). Transport errors also retry.
// 429 respects Retry-After header. Auth failures, 3xx, and 4xx (except 429) answer at once.
// Breaker records outcome of the final attempt: success if any retry succeeds, failure if
// all retries fail. Attempts and the breaker's fails counter are asserted so a refactor
// cannot silently change how often an upstream is asked or what counts as an outage
// (not-found must not trip the circuit).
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
		{429, skin.ErrUnavailable, 2}, // retries once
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
		code      int
		wantErr   error
		wantFails int
	}{
		{200, nil, 0},
		{404, skin.ErrNotFound, 0},
		{429, skin.ErrUnavailable, 1},
		{500, skin.ErrUnavailable, 1},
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
		if c.fails != tc.wantFails {
			t.Fatalf("status %d: breaker fails=%d, want %d (not-found must not count as outage)", tc.code, c.fails, tc.wantFails)
		}
	}
}
