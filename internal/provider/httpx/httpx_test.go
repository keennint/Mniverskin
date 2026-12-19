package httpx

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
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

func TestIsReservedIP(t *testing.T) {
	tests := []struct {
		ip       string
		expected bool
	}{
		// Loopback
		{"127.0.0.1", true},
		{"::1", true},
		// Private RFC1918
		{"10.0.0.1", true},
		{"10.255.255.255", true},
		{"172.16.0.1", true},
		{"172.31.255.255", true},
		{"192.168.0.1", true},
		{"192.168.255.255", true},
		// CGNAT
		{"100.64.0.1", true},
		{"100.127.255.255", true},
		// Link-local
		{"169.254.1.1", true}, // IsLinkLocalUnicast = true
		// Multicast
		{"239.255.255.255", true},
		{"224.0.0.1", true},
		// Unspecified
		{"0.0.0.0", true},
		{"0.1.2.3", true}, // 0.0.0.0/8 "this network"
		// Reserved for benchmarking
		{"198.18.0.1", true},
		{"198.19.255.255", true},
		// IETF protocol assignments
		{"192.0.0.1", true},   // 192.0.0.0/24
		{"192.0.0.14", true},  // 192.0.0.0/24
		{"192.0.0.255", true}, // 192.0.0.0/24
		// Future use
		{"240.0.0.1", true},
		{"255.255.255.255", true},
		// Public IPs - should NOT be reserved
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"151.101.1.69", false},
		{"192.0.1.1", false},    // not 192.0.0.x
		{"192.0.2.1", false},    // TEST-NET-1, not reserved
		{"198.51.100.1", false}, // TEST-NET-2, not reserved
		{"203.0.113.1", false},  // TEST-NET-3, not reserved
		{"192.30.90.1", false},  // example.com
	}

	for _, tc := range tests {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("failed to parse IP: %s", tc.ip)
		}
		got := isReservedIP(ip)
		if got != tc.expected {
			t.Errorf("isReservedIP(%s) = %v, want %v", tc.ip, got, tc.expected)
		}
	}

	// nil IP should return false
	if isReservedIP(nil) {
		t.Error("isReservedIP(nil) = true, want false")
	}
}

func TestSameHostClientRejectsCrossHostRedirect(t *testing.T) {
	host := "example.com"
	client := SameHostClient(5*time.Second, host)

	// Server that redirects to a different host
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://evil.com/dst")
		w.WriteHeader(http.StatusFound)
	}))
	defer redirectSrv.Close()

	req, err := http.NewRequest(http.MethodGet, redirectSrv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	// The redirect check runs on the redirect target URL, which is evil.com
	// So SameHostClient should reject it
	resp, err := client.Do(req)
	if err == nil {
		resp.Body.Close()
		t.Fatal("expected redirect rejection, got success")
	}
	errMsg := err.Error()
	if !strings.Contains(errMsg, "evil.com") || !strings.Contains(errMsg, "example.com") {
		t.Fatalf("expected host-leave error mentioning both hosts, got: %v", err)
	}
}

func TestSameHostClientAllowsSameHostRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	// Parse the test server URL to get the actual host
	targetURL, _ := url.Parse(target.URL)

	// Server that redirects to a different server on the pinned host: the
	// redirect itself must be allowed (the first hop's host is irrelevant).
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", target.URL)
		w.WriteHeader(http.StatusFound)
	}))
	defer redirectSrv.Close()

	// Use a client with the actual target host
	redirectClient := SameHostClient(5*time.Second, targetURL.Host)

	req, err := http.NewRequest(http.MethodGet, redirectSrv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := redirectClient.Do(req)
	if err != nil {
		t.Fatalf("expected redirect acceptance, got error: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
}
