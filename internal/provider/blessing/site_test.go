package blessing

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/skin"
)

// fake is a minimal Blessing Skin server: CustomSkinAPI, Yggdrasil and the skin library.
func fake(t *testing.T) *httptest.Server {
	t.Helper()
	var srv *httptest.Server
	mux := http.NewServeMux()
	png := func(w http.ResponseWriter, _ *http.Request) { w.Write(assets.Steve) }
	mux.HandleFunc("/csl/textures/", png)
	mux.HandleFunc("/textures/", png)
	mux.HandleFunc("/csl/Alex.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"username":"Alex","skins":{"slim":"abc123","default":null},"cape":"cafe99"}`))
	})
	mux.HandleFunc("/csl/Steve.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"username":"Steve","skins":{"default":"abc123"},"cape":null}`))
	})
	// "Big" answers over the 64KB CSL cap; "Down" is a 5xx outage; "Miss" is a 404.
	mux.HandleFunc("/csl/Big.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Write(make([]byte, 1<<17))
	})
	mux.HandleFunc("/csl/Down.json", func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	})
	mux.HandleFunc("/csl/Miss.json", func(w http.ResponseWriter, _ *http.Request) {
		http.NotFound(w, nil)
	})
	// Names the CSL endpoint knows nothing about answer {}, like the real servers do.
	mux.HandleFunc("/csl/", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) })
	mux.HandleFunc("/api/yggdrasil/api/profiles/minecraft", func(w http.ResponseWriter, r *http.Request) {
		var names []string
		json.NewDecoder(r.Body).Decode(&names)
		if len(names) == 1 && (strings.EqualFold(names[0], "bob") || strings.EqualFold(names[0], "big") || strings.EqualFold(names[0], "miss")) {
			w.Write([]byte(`[{"id":"0123456789abcdef0123456789abcdef","name":"` + names[0] + `"}]`))
			return
		}
		w.Write([]byte(`[]`))
	})
	mux.HandleFunc("/api/yggdrasil/sessionserver/session/minecraft/profile/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "0123456789abcdef0123456789abcdef") {
			http.NotFound(w, r)
			return
		}
		payload, _ := json.Marshal(map[string]any{"textures": map[string]any{
			"SKIN": map[string]any{"url": srv.URL + "/textures/feed01", "metadata": map[string]string{"model": "slim"}},
			"CAPE": map[string]any{"url": srv.URL + "/textures/cape01"},
		}})
		prop, _ := json.Marshal(map[string]any{"properties": []map[string]string{{"name": "textures", "value": base64.StdEncoding.EncodeToString(payload)}}})
		w.Write(prop)
	})
	mux.HandleFunc("/skinlib/info/7", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"tid":7,"type":"alex","hash":"beef01","public":true}`))
	})
	mux.HandleFunc("/skinlib/info/8", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"tid":8,"type":"cape","hash":"beef02","public":true}`))
	})
	mux.HandleFunc("/skinlib/info/9", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"tid":9,"type":"steve","hash":"beef03","public":false}`))
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestSiteFetch(t *testing.T) {
	s := New("fake", fake(t).URL)
	ctx := context.Background()

	sk, err := s.Fetch(ctx, "Alex")
	if err != nil || !sk.Slim {
		t.Fatalf("CSL slim skin: %v slim=%v", err, sk != nil && sk.Slim)
	}
	if sk, err = s.Fetch(ctx, "Steve"); err != nil || sk.Slim {
		t.Fatalf("CSL default skin: %v", err)
	}
	// Not in the CSL answer: the Yggdrasil fallback finds it by name, case-insensitively.
	if sk, err = s.Fetch(ctx, "BOB"); err != nil || !sk.Slim {
		t.Fatalf("Yggdrasil fallback: %v", err)
	}
	if _, err = s.Fetch(ctx, "nobody"); !errors.Is(err, skin.ErrNotFound) {
		t.Fatalf("unknown player: %v", err)
	}
}

func TestSiteUUIDAndTextureID(t *testing.T) {
	s := New("fake", fake(t).URL)
	ctx := context.Background()
	if sk, err := s.FetchUUID(ctx, "0123456789abcdef0123456789abcdef"); err != nil || !sk.Slim {
		t.Fatalf("uuid: %v", err)
	}
	if _, err := s.FetchUUID(ctx, "ffffffffffffffffffffffffffffffff"); !errors.Is(err, skin.ErrNotFound) {
		t.Fatalf("unknown uuid: %v", err)
	}
	if sk, err := s.FetchTextureID(ctx, "7"); err != nil || !sk.Slim {
		t.Fatalf("tid alex: %v", err)
	}
	for _, tid := range []string{"8", "9", "404"} { // cape, private, missing
		if _, err := s.FetchTextureID(ctx, tid); !errors.Is(err, skin.ErrNotFound) {
			t.Errorf("tid %s: %v", tid, err)
		}
	}
}

func TestSiteCape(t *testing.T) {
	srv := fake(t)
	s := New("fake", srv.URL)
	ctx := context.Background()
	// The fake serves the Steve skin PNG for every texture; as a 64x64 image it is a valid cape size too.
	if b, err := s.FetchCape(ctx, "Alex"); err != nil || len(b) == 0 {
		t.Fatalf("CSL cape: %v", err)
	}
	if b, err := s.FetchCape(ctx, "Bob"); err != nil || len(b) == 0 {
		t.Fatalf("Yggdrasil cape: %v", err)
	}
	if _, err := s.FetchCape(ctx, "Steve"); !errors.Is(err, skin.ErrNotFound) {
		t.Fatalf("no cape: %v", err)
	}
}

// TestSiteCapeCSLErrors pins FetchCape's error handling end to end: an oversized
// (>64KB) or missing CSL answer falls back to Yggdrasil, a real outage does not.
func TestSiteCapeCSLErrors(t *testing.T) {
	s := New("fake", fake(t).URL)
	ctx := context.Background()
	if b, err := s.FetchCape(ctx, "Big"); err != nil || len(b) == 0 {
		t.Fatalf("oversized CSL body must fall back to Yggdrasil: err=%v len=%d", err, len(b))
	}
	if b, err := s.FetchCape(ctx, "Miss"); err != nil || len(b) == 0 {
		t.Fatalf("missing CSL player must fall back to Yggdrasil: err=%v len=%d", err, len(b))
	}
	if _, err := s.FetchCape(ctx, "Down"); !errors.Is(err, skin.ErrUnavailable) {
		t.Fatalf("CSL outage must propagate, not be swallowed: %v", err)
	}
}

func TestSiteRejectsForeignTextureHost(t *testing.T) {
	evil := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(assets.Steve) }))
	defer evil.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/yggdrasil/api/profiles/minecraft", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`[{"id":"0123456789abcdef0123456789abcdef","name":"Bob"}]`))
	})
	mux.HandleFunc("/api/yggdrasil/sessionserver/session/minecraft/profile/", func(w http.ResponseWriter, _ *http.Request) {
		payload, _ := json.Marshal(map[string]any{"textures": map[string]any{"SKIN": map[string]any{"url": evil.URL + "/x"}}})
		prop, _ := json.Marshal(map[string]any{"properties": []map[string]string{{"name": "textures", "value": base64.StdEncoding.EncodeToString(payload)}}})
		w.Write(prop)
	})
	mux.HandleFunc("/csl/", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte(`{}`)) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	if _, err := New("fake", srv.URL).Fetch(context.Background(), "Bob"); !errors.Is(err, skin.ErrNotFound) {
		t.Fatalf("texture from another host must be refused, got %v", err)
	}
}

func TestNewRejectsBadRoot(t *testing.T) {
	for _, r := range []string{"", "ftp://x", "not a url", "https://"} {
		if New("x", r) != nil {
			t.Errorf("New(%q) should be nil", r)
		}
	}
}
