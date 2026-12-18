package elyby

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"skinapi/internal/provider/httpx"
	"skinapi/internal/skin"
)

type rewrite struct{ to *url.URL }

func (t rewrite) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.URL.Scheme, r2.URL.Host = t.to.Scheme, t.to.Host
	return http.DefaultTransport.RoundTrip(r2)
}

func setup(t *testing.T, h http.HandlerFunc) *ElyBy {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	c := httpx.NewWithHTTP("Ely.by", &http.Client{Transport: rewrite{u}})
	return &ElyBy{api: c, tex: c}
}

func pngBytes(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestFetchNotFound(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"empty body": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) },
		"404":        func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) },
		"no skin":    func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) },
	} {
		_, err := setup(t, h).Fetch(context.Background(), "nobody")
		if !errors.Is(err, skin.ErrNotFound) {
			t.Errorf("%s: got %v, want ErrNotFound", name, err)
		}
	}
}

func TestFetchOutage(t *testing.T) {
	e := setup(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })
	_, err := e.Fetch(context.Background(), "x")
	if !errors.Is(err, skin.ErrUnavailable) {
		t.Fatalf("got %v, want ErrUnavailable", err)
	}
}

func TestFetchSkinAndCape(t *testing.T) {
	e := setup(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/textures/") {
			w.Write([]byte(`{"SKIN":{"url":"http://` + r.Host + `/s.png","metadata":{"model":"slim"}},"CAPE":{"url":"http://` + r.Host + `/c.png"}}`))
			return
		}
		w.Write(pngBytes(64, 64))
	})
	s, err := e.Fetch(context.Background(), "Steve")
	if err != nil || s == nil {
		t.Fatalf("fetch: %v", err)
	}
	if b, err := e.FetchCape(context.Background(), "Steve"); err != nil || len(b) == 0 {
		t.Fatalf("cape: %v", err)
	}
}
