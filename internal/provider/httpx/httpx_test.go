package httpx

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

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

// TestCancelledProbeRecovers verifies that a probe whose context is cancelled still
// records, so the breaker cannot get stuck rejecting the provider forever.
func TestCancelledProbeRecovers(t *testing.T) {
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer failSrv.Close()

	hang := make(chan struct{})
	hangSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-hang
		w.WriteHeader(200)
	}))
	defer hangSrv.Close()
	defer close(hang)

	c := NewWithHTTP("cancel-probe", failSrv.Client())
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		_, _ = c.GetBytes(ctx, failSrv.URL, 1024)
	}
	c.openTil = time.Time{} // cooldown expired

	// Probe whose request is cancelled mid-flight.
	probeCtx, cancel := context.WithCancel(ctx)
	go func() {
		time.Sleep(50 * time.Millisecond) // let the probe reach the handler
		cancel()
	}()
	if _, err := c.GetBytes(probeCtx, hangSrv.URL, 1024); err == nil {
		t.Fatal("expected ctx error from cancelled probe")
	}

	// The cancelled probe must have been recorded: next request is admitted.
	if !c.allowed() {
		t.Fatal("breaker stuck after cancelled probe")
	}
}

// TestCircuitBreakerSingleProbe verifies that after the cooldown expires,
// only one probe is admitted while concurrent requests are rejected until the probe completes.
func TestCircuitBreakerSingleProbe(t *testing.T) {
	// Server that always returns 500
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
	}))
	defer failSrv.Close()

	// Create a client and force 5 failures to open the circuit
	c := NewWithHTTP("probe-test", failSrv.Client())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for i := 0; i < 5; i++ {
		_, _ = c.GetBytes(ctx, failSrv.URL, 1024)
	}

	// Circuit should be open now
	if c.allowed() {
		t.Fatal("circuit should be open after 5 failures")
	}

	// Set openTil into the past to simulate cooldown expiry
	c.openTil = time.Time{} // same package, unexported fields accessible

	// Now create a NEW server that blocks the first request (probe)
	// and a NEW client for it - don't reuse connections from the old server
	probeCh := make(chan struct{})
	probeReleased := make(chan struct{})
	probeSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-probeCh
		close(probeReleased)
		w.WriteHeader(200)
	}))
	defer probeSrv.Close()

	// Use a fresh client for the probe server to avoid connection reuse
	c.http = &http.Client{Timeout: 5 * time.Second}

	// First Get should be admitted (probe)
	probeDone := make(chan struct{})
	probeStarted := make(chan struct{})
	go func() {
		close(probeStarted)
		_, _ = c.GetBytes(ctx, probeSrv.URL, 1024)
		close(probeDone)
	}()

	// Wait for probe to start and call allowed()
	<-probeStarted

	// Give the probe goroutine time to call allowed() and set probing=true
	time.Sleep(10 * time.Millisecond)

	// Second concurrent Get should be rejected while probe is in flight
	if c.allowed() {
		t.Fatal("second request should be rejected while probe is in flight")
	}

	// Release the probe with success (200)
	close(probeCh)
	<-probeReleased
	<-probeDone

	// Now the circuit should be closed again and allow requests
	if !c.allowed() {
		t.Fatal("circuit should be closed after successful probe")
	}

	// Verify concurrent requests work after probe completes
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = c.GetBytes(ctx, probeSrv.URL, 1024)
		}()
	}
	wg.Wait()
}
