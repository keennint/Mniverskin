package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"skinapi/internal/imgutil"
	"skinapi/internal/metrics"
	"skinapi/internal/provider"
	"skinapi/internal/service"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

// capeRequest validates the player and priority shared by the cape endpoints and looks the cape up.
// ok is false once an error response has been written.
func (s *Server) capeRequest(w http.ResponseWriter, r *http.Request, player string) (b []byte, ok bool) {
	if utf8.RuneCountInString(player) > 36 || !usernameRe.MatchString(player) {
		badRequest(w, "Invalid username.")
		return nil, false
	}
	s.applyPlayerParams(r, player)
	priority := r.URL.Query().Get("priority")
	if _, valid := s.svc.Order(priority); !valid {
		badRequest(w, priorityHelp)
		return nil, false
	}
	res := s.svc.LookupCape(r.Context(), player, priority)
	switch res.Status {
	case service.Found:
		return res.Cape, true
	case service.Unavailable:
		w.Header().Set("Retry-After", "20")
		http.Error(w, "Cape sources are temporarily unavailable.", http.StatusServiceUnavailable)
	default:
		http.Error(w, "No cape.", http.StatusNotFound)
	}
	return nil, false
}

// capeForRender decodes the player's cape for iso 3D renders. It returns nil when the
// request set cape=0, the player has no cape, or the cape cannot be decoded — those
// renders are skin-only, exactly like a renderer without cape support. degraded is
// true when a cape source was unavailable, so the capless render must not be cached
// as if it were the player's permanent appearance.
// Re-apply applyPlayerParams before reading URL params so that @name.param exceptions
// are accounted for (they are applied in serveImage before this call, but this guard
// ensures consistency if capeForRender is invoked from other paths).
func (s *Server) capeForRender(r *http.Request, player, priority string) (cape *image.NRGBA, degraded bool) {
	s.applyPlayerParams(r, player)
	if !(skintype.Params{Q: r.URL.Query()}.Flag("cape", true)) {
		return nil, false
	}
	res := s.svc.LookupCape(r.Context(), player, priority)
	if res.Status == service.Unavailable {
		return nil, true
	}
	if res.Status != service.Found || !skin.ValidCape(res.Cape) {
		return nil, false
	}
	src, err := png.Decode(bytes.NewReader(res.Cape))
	if err != nil {
		return nil, false
	}
	full := imgutil.New(src.Bounds().Dx(), src.Bounds().Dy())
	draw.Draw(full, full.Rect, src, src.Bounds().Min, draw.Src)
	return full, false
}

// serveCape serves the raw cape texture: /cape/{player}.
func (s *Server) serveCape(w http.ResponseWriter, r *http.Request, player string) {
	b, ok := s.capeRequest(w, r, player)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", cacheControl(false))
	w.Write(b)
}

// serveCapeFront draws the outside of the cape scaled to a height of size: /capefront/{player}[/{size}].
func (s *Server) serveCapeFront(w http.ResponseWriter, r *http.Request, player, sizeSeg string) {
	s.applyPlayerParams(r, player)
	size := 160
	raw := sizeSeg
	if raw == "" {
		raw = r.URL.Query().Get("size")
	}
	if raw != "" {
		n, err := strconv.Atoi(strings.TrimSuffix(raw, ".png"))
		if err != nil || n < minSize || n > maxSize {
			badRequest(w, "Size must be between 8 and 512.")
			return
		}
		size = n
	}
	key := renderKey(r)
	if img, ok := s.renders.Get(key); ok {
		writeImage(w, r, img, false)
		return
	}
	b, ok := s.capeRequest(w, r, player)
	if !ok {
		return
	}
	if !skin.ValidCape(b) {
		http.Error(w, "No cape.", http.StatusNotFound)
		return
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		http.Error(w, "No cape.", http.StatusNotFound)
		return
	}
	full := imgutil.New(src.Bounds().Dx(), src.Bounds().Dy())
	draw.Draw(full, full.Rect, src, src.Bounds().Min, draw.Src)
	// The outside face is 10x16 pixels at (1,1) on a 64x32 cape (and on the old 22x17 layout);
	// HD capes scale both by width/64.
	k := max(1, full.Rect.Dx()/64)
	front := imgutil.Crop(full, k, k, 10*k, 16*k)
	var buf bytes.Buffer
	if err := imgutil.EncodePNG(&buf, imgutil.Nearest(front, max(1, size*10/16), size)); err != nil {
		http.Error(w, "Render failed.", http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(buf.Bytes())
	img := rendered{buf.Bytes(), `"` + hex.EncodeToString(sum[:8]) + `"`, nil}
	s.renders.Set(key, img, 5*time.Minute)
	writeImage(w, r, img, false)
}

// providersStatus lists every provider with its priority digit and recent health.
func (s *Server) providersStatus(w http.ResponseWriter, r *http.Request) {
	full := s.metricsAuth(r)
	stats := map[string]metrics.Provider{}
	for _, p := range metrics.Providers() {
		stats[p.Name] = p
	}
	type entry struct {
		Name     string            `json:"name"`
		Priority int               `json:"priority"`
		Default  int               `json:"defaultPosition,omitempty"` // 1-based, 0 when not in PROVIDERS
		Cape     bool              `json:"cape"`
		UUID     bool              `json:"uuid"`
		Stats    *metrics.Provider `json:"stats,omitempty"`
	}
	pos := map[string]int{}
	for i, n := range s.cfg.Providers {
		pos[n] = i + 1
	}
	var out []entry
	for _, p := range provider.All() {
		_, cape := p.(provider.CapeProvider)
		_, uuid := p.(provider.UUIDProvider)
		e := entry{Name: p.Name(), Priority: p.ID(), Default: pos[p.Name()], Cape: cape, UUID: uuid}
		if st, ok := stats[p.Name()]; ok {
			if !full {
				st.LastError, st.LastErrText = "", "" // hide upstream URLs unless the operator's token is present
			}
			e.Stats = &st
		}
		out = append(out, e)
	}
	writeJSON(w, map[string]any{"providers": out})
}

func (s *Server) metricsText(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	metrics.Write(w)
}

// statusWriter records the response status for the access log.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

var quietPaths = map[string]bool{"/styles.css": true, "/script.js": true, "/favicon.svg": true, "/favicon.ico": true, "/health": true, "/metrics": true}

// accessLog writes one structured line per API request (not for the site's static files).
func accessLog(cfgTrust bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if quietPaths[r.URL.Path] {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		query := r.URL.RawQuery
		// METRICS_TOKEN: log the scrubbed query, never the raw one. % joins the
		// scrub path because an encoded key (to%6Ben=) still authenticates.
		if strings.Contains(query, "token=") || strings.Contains(query, "%") {
			q := r.URL.Query()
			q.Del("token")
			query = q.Encode()
		}
		slog.Info("request", "method", r.Method, "path", r.URL.Path, "query", query,
			"status", sw.status, "ms", time.Since(start).Milliseconds())
	})
}
