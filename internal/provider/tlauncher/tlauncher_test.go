package tlauncher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skinapi/internal/provider/httpx"
	"skinapi/internal/skin"
)

func mkPNG(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 50, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

type rewriteTransport struct {
	base http.RoundTripper
	to   string
}

func (t rewriteTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	u := *r2.URL
	toURL := mustParseURL(t.to)
	u.Scheme = toURL.Scheme
	u.Host = toURL.Host
	r2.URL = &u
	r2.Host = toURL.Host
	return t.base.RoundTrip(r2)
}

func mustParseURL(s string) *struct{ Scheme, Host string } {
	parts := strings.SplitN(strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://"), "/", 2)
	scheme := "https"
	if strings.HasPrefix(s, "http://") {
		scheme = "http"
	}
	return &struct{ Scheme, Host string }{Scheme: scheme, Host: parts[0]}
}

func newTestProvider(profileBase string, client *http.Client) *TLauncher {
	api := httpx.NewWithHTTP("TLauncher", client)
	tex := httpx.NewWithHTTP("TLauncher textures", client)
	return &TLauncher{profileBase: profileBase, api: api, tex: tex}
}

func TestFetchValidSlim(t *testing.T) {
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/profile/") {
			if !strings.HasSuffix(r.URL.Path, "/Steve") {
				t.Fatalf("path: %s", r.URL.Path)
			}
			json.NewEncoder(w).Encode(map[string]any{
				"SKIN": map[string]any{"url": "https://textures.example.test/skin.png", "metadata": map[string]any{"model": "slim"}},
			})
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(mkPNG(64, 64))
	}))
	defer both.Close()

	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	sk, err := tl.Fetch(context.Background(), "Steve")
	if err != nil {
		t.Fatal(err)
	}
	if !sk.Slim || sk.K != 1 {
		t.Fatalf("slim=%v k=%d", sk.Slim, sk.K)
	}
}

func TestFetchMissingOrBadProfile(t *testing.T) {
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html>not json</html>"))
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	_, err := tl.Fetch(context.Background(), "nobody")
	if !errors.Is(err, skin.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestFetchRejectsBadTextureURL(t *testing.T) {
	bad := []string{
		"http://127.0.0.1/skin.png",
		"http://169.254.169.254/latest/meta-data/",
		"https://localhost/skin.png",
		"https://opencode.railway.internal/secret",
		"https://foo.local/skin.png",
		"https://127.0.0.1/skin.png",
		"https://10.0.0.1/skin.png",
		"ftp://example.com/skin.png",
		"httpx://example.com/skin.png",
		"",
	}
	for _, u := range bad {
		both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(map[string]any{"SKIN": map[string]any{"url": u}})
		}))
		client := both.Client()
		client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
		tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
		_, err := tl.Fetch(context.Background(), "Steve")
		both.Close()
		if !errors.Is(err, skin.ErrNotFound) {
			t.Fatalf("url %q: got %v want ErrNotFound", u, err)
		}
	}
}

func TestFetchRejectsBadName(t *testing.T) {
	called := false
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(200)
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`} {
		called = false
		_, err := tl.Fetch(context.Background(), name)
		if !errors.Is(err, skin.ErrNotFound) {
			t.Fatalf("name %q: got %v", name, err)
		}
		if called {
			t.Fatalf("name %q: should not call upstream", name)
		}
	}
}

func TestSafeTextureURL(t *testing.T) {
	if _, err := safeTextureURL("https://textures.minecraft.net/foo.png"); err != nil {
		t.Fatalf("expected ok: %v", err)
	}
	got, err := safeTextureURL("http://auth.tlauncher.org/skin/fileservice/skins/skin_notch.png")
	if err != nil {
		t.Fatalf("expected ok: %v", err)
	}
	if !strings.HasPrefix(got, "https://") {
		t.Fatalf("http URL not upgraded: %s", got)
	}
}

func TestFetchAcceptsPlainHTTPTextureURL(t *testing.T) {
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/profile/") {
			w.Write([]byte(`{"SKIN":{"url":"http://auth.tlauncher.org/skin/fileservice/skins/skin_notch.png"}}`))
			return
		}
		if r.URL.Scheme == "http" {
			t.Fatalf("texture fetched over http")
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(mkPNG(64, 64))
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	sk, err := tl.Fetch(context.Background(), "Steve")
	if err != nil {
		t.Fatal(err)
	}
	if sk == nil || sk.K != 1 {
		t.Fatalf("bad skin: %#v", sk)
	}
}

func TestTextureClientBlocksRedirectToPrivate(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(mkPNG(64, 64))
	}))
	defer target.Close()
	redir := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1"+r.URL.Path, http.StatusFound)
	}))
	defer redir.Close()

	client := redir.Client()
	client.CheckRedirect = safeTextureClient(0).CheckRedirect
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	// Force texture fetch through redir (profile returns URL pointing to redir host, rewritten by transport).
	profile := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"SKIN": map[string]any{"url": "https://textures.example.test/skin.png"}})
	}))
	defer profile.Close()
	pclient := profile.Client()
	base := pclient.Transport
	pclient.Transport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "/profile/") {
			r2 := r.Clone(r.Context())
			u := *r2.URL
			to := mustParseURL(profile.URL)
			u.Scheme, u.Host = to.Scheme, to.Host
			r2.URL = &u
			r2.Host = to.Host
			return base.RoundTrip(r2)
		}
		// texture fetch goes to redir
		r2 := r.Clone(r.Context())
		u := *r2.URL
		to := mustParseURL(redir.URL)
		u.Scheme, u.Host = to.Scheme, to.Host
		r2.URL = &u
		r2.Host = to.Host
		return base.RoundTrip(r2)
	})
	pclient.CheckRedirect = safeTextureClient(0).CheckRedirect
	tl = &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", pclient), tex: httpx.NewWithHTTP("TLauncher textures", pclient)}
	_, err := tl.Fetch(context.Background(), "Steve")
	if err == nil {
		t.Fatalf("expected redirect block error")
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchHDIncompressiblePNG(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 1024, 512))
	state := uint64(12345)
	for i := range img.Pix {
		state = state*6364136223846793005 + 1442695040888963407
		img.Pix[i] = byte(state >> 33)
	}
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if buf.Len() < 1024*1024 {
		t.Fatalf("test PNG too compressible: %d bytes", buf.Len())
	}

	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/profile/") {
			w.Write([]byte(`{"SKIN":{"url":"http://auth.tlauncher.org/skin/fileservice/skins/hd.png"}}`))
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(buf.Bytes())
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	sk, err := tl.Fetch(context.Background(), "Steve")
	if err != nil {
		t.Fatal(err)
	}
	if sk.K != 16 {
		t.Fatalf("K=%d want 16", sk.K)
	}
}

func TestFetchCape(t *testing.T) {
	cloak := mkPNG(512, 256)
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/profile/") {
			w.Write([]byte(`{"CAPE":{"url":"http://auth.tlauncher.org/skin/fileservice/cloaks/cloak_yoda.png"},"SKIN":{"url":"http://auth.tlauncher.org/skin/fileservice/skins/hd.png"}}`))
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(cloak)
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	b, err := tl.FetchCape(context.Background(), "yoda")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != len(cloak) {
		t.Fatalf("got %d bytes, want %d", len(b), len(cloak))
	}
}

func TestFetchCapeMissing(t *testing.T) {
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"SKIN":{"url":"http://auth.tlauncher.org/skin/fileservice/skins/hd.png"}}`))
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	_, err := tl.FetchCape(context.Background(), "Steve")
	if !errors.Is(err, skin.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestFetchCapeRejectsPrivateURL(t *testing.T) {
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"CAPE":{"url":"http://127.0.0.1/cloak.png"},"SKIN":{}}`))
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	_, err := tl.FetchCape(context.Background(), "Steve")
	if !errors.Is(err, skin.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestFetchCapeRejectsBadName(t *testing.T) {
	called := false
	both := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
	}))
	defer both.Close()
	client := both.Client()
	client.Transport = rewriteTransport{base: client.Transport, to: both.URL}
	tl := &TLauncher{profileBase: "https://auth.example.test/profile/", api: httpx.NewWithHTTP("TLauncher", client), tex: httpx.NewWithHTTP("TLauncher textures", client)}
	for _, name := range []string{"", ".", "..", "a/b", `a\b`} {
		called = false
		_, err := tl.FetchCape(context.Background(), name)
		if !errors.Is(err, skin.ErrNotFound) || called {
			t.Fatalf("name %q: err=%v called=%v", name, err, called)
		}
	}
}
