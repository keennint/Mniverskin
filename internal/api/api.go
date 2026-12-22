// Package api is the HTTP layer. It only talks to the provider, skintype and service registries.
package api

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"skinapi/internal/cache"
	"skinapi/internal/config"
	"skinapi/internal/imgutil"
	"skinapi/internal/metrics"
	"skinapi/internal/provider"
	"skinapi/internal/ratelimit"
	"skinapi/internal/service"
	"skinapi/internal/site"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

var usernameRe = regexp.MustCompile(`^[\p{L}\p{N}\-_.!$%^&*()\[\]:;]+$`)

const (
	minSize, maxSize   = 8, 512
	minScale, maxScale = 0.1, 4.0
	maxOffset          = 2048
	priorityHelp       = "Invalid priority. Use distinct digits: 1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix, 5 Drasl, 6 Blessing Skin, 7 LittleSkin (e.g. ?priority=213)."
)

type rendered struct {
	png  []byte
	etag string
	src  *skin.Skin // the skin this image was drawn from; nil for fallback images
}

type Server struct {
	cfg        config.Config
	svc        *service.Service
	renders    *cache.Cache[rendered]
	sched      *scheduler
	traceSlots chan struct{}
}

func New(cfg config.Config, svc *service.Service) http.Handler {
	svc.SetLookupLimits(cfg.LookupBudgetPerMinute, cfg.LookupMaxConcurrent)
	slots := cfg.TraceConcurrency
	if slots < 1 {
		slots = 4 // unset in a hand-built Config; matches the TRACE_CONCURRENCY default
	}
	s := &Server{
		cfg:        cfg,
		svc:        svc,
		renders:    cache.New(64<<20, func(r rendered) int64 { return int64(len(r.png)) }),
		sched:      newScheduler(cfg.RenderConcurrency, cfg.RenderMaxQueue),
		traceSlots: make(chan struct{}, slots),
	}
	m := http.NewServeMux()
	// The 3D viewer page (/3d/{player}) is an API feature and loads this bundle, so it is always served.
	m.HandleFunc("GET /skinview3d.bundle.js", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "skinview3d.bundle.js") })
	if cfg.DisableSite {
		// API only: "/" answers with the JSON index and the docs page, its assets and the tracer are not served.
		m.HandleFunc("GET /{$}", s.index)
	} else {
		m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			if site.WantsHTML(r) {
				site.ServeIndex(w, r, cfg.TrustProxy)
				return
			}
			s.index(w, r)
		})
		m.HandleFunc("GET /styles.css", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "styles.css") })
		m.HandleFunc("GET /script.js", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "script.js") })
		m.HandleFunc("GET /Oxanium-VF.woff2", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "Oxanium-VF.woff2") })
		m.HandleFunc("GET /favicon.svg", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "favicon.svg") })
		m.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "favicon.svg") })
		m.HandleFunc("GET /types.json", func(w http.ResponseWriter, r *http.Request) { site.Serve(w, r, "types.json") })
		m.HandleFunc("GET /trace/{player}", s.trace)
		m.HandleFunc("GET /timings", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, map[string]any{"phases": metrics.Phases()}) })
	}
	m.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]string{"status": "ok"})
	})
	m.HandleFunc("GET /providers", s.providersStatus)
	m.HandleFunc("GET /metrics", s.metricsText)
	m.HandleFunc("GET /{a}/{b}", s.dispatch)
	m.HandleFunc("GET /{a}/{b}/{c}", s.dispatch)
	return headers(accessLog(cfg.TrustProxy, limit(cfg, m)))
}

// headers adds CORS (so other sites and the playground can read status, size and ETag) and basic hardening.
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Expose-Headers", "X-Skin-Model, ETag, Retry-After")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if !strings.HasPrefix(r.URL.Path, "/3d/") { // the /3d viewer is an embeddable feature (docs show iframe embeds); the docs page and all else keep clickjacking protection
			h.Set("X-Frame-Options", "deny")
		}
		next.ServeHTTP(w, r)
	})
}

// unlimited paths are the site itself and the health check; only rendering is rate limited.
var unlimited = map[string]bool{"/": true, "/health": true, "/styles.css": true, "/script.js": true, "/favicon.svg": true, "/favicon.ico": true, "/skinview3d.bundle.js": true, "/providers": true, "/metrics": true, "/timings": true, "/types.json": true}

func limit(cfg config.Config, next http.Handler) http.Handler {
	g := ratelimit.New(cfg.GlobalRateLimitPerMinute)
	l := ratelimit.New(cfg.RateLimitPerMinute)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// per-IP first: Allow counts every request it reaches, so denying a flood
		// here keeps it off the global budget — one loud IP can't 429 everyone
		// else. The global ceiling then catches what per-IP can't: a distributed
		// flood that stays under the per-IP cap. Busy single-client setups (a
		// Discord bot) are bounded by the per-IP knob — raise it, or set it to 0
		// and rely on the global ceiling.
		if !unlimited[r.URL.Path] && !l.Allow(clientIP(cfg, r)) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "Too many requests.", http.StatusTooManyRequests)
			return
		}
		if !unlimited[r.URL.Path] && !g.Allow("global") {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "Too many requests.", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(cfg config.Config, r *http.Request) string {
	if cfg.TrustProxy {
		// The proxy appends the real client address, so the rightmost entry can't be spoofed.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// metricsAuth reports whether this request may see upstream error details on the
// diagnostics endpoints (/providers, /trace): METRICS_TOKEN via Authorization
// header or ?token=. With no token configured the details stay hidden.
func (s *Server) metricsAuth(r *http.Request) bool {
	tok := s.cfg.MetricsToken
	if tok == "" {
		return false
	}
	if after, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok &&
		subtle.ConstantTimeCompare([]byte(strings.TrimSpace(after)), []byte(tok)) == 1 {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("token")), []byte(tok)) == 1
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) index(w http.ResponseWriter, _ *http.Request) {
	var provs []map[string]any
	for _, p := range provider.All() {
		provs = append(provs, map[string]any{"name": p.Name(), "priority": p.ID()})
	}
	writeJSON(w, map[string]any{
		"name":      "Skin API",
		"types":     skintype.Names(),
		"providers": provs,
		"usage":     "/{type}/{username}[/{size}][.png]; /{username}/{size} is shorthand for avatar; /cape/{username} and /capefront/{username}[/{size}] for capes; /providers; /metrics",
	})
}

// dispatch routes /{type}/{player}[/{size}] and the /{player}/{size} avatar shorthand.
func (s *Server) dispatch(w http.ResponseWriter, r *http.Request) {
	a, b, c := r.PathValue("a"), r.PathValue("b"), r.PathValue("c")
	switch a {
	case "cape":
		if c == "" {
			s.serveCape(w, r, strings.TrimSuffix(b, ".png"))
			return
		}
	case "capefront":
		s.serveCapeFront(w, r, b, c)
		return
	}
	if _, ok := skintype.Get(a); ok {
		// A per-player "@name.type=body" exception swaps the image type for that player only.
		plain := r.URL.Query().Has("type") // only an exception may change the type, not a plain ?type=
		s.applyPlayerParams(r, b)
		if nt := r.URL.Query().Get("type"); nt != "" && !plain {
			if _, ok := skintype.Get(nt); ok {
				// Rewrite the path too, so the render cache key is the same as a plain request for that type.
				r.URL.Path = strings.Replace(r.URL.Path, "/"+a+"/", "/"+nt+"/", 1)
				q := r.URL.Query()
				q.Del("type")
				r.URL.RawQuery = q.Encode()
				a = nt
			}
		}
		t, _ := skintype.Get(a)
		s.serve(w, r, t, b, c)
		return
	}
	if c == "" {
		if t, ok := skintype.Get("avatar"); ok {
			s.serve(w, r, t, a, b)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, t any, player, sizeSeg string) {
	if utf8.RuneCountInString(player) > 36 || !usernameRe.MatchString(player) {
		http.Error(w, "Invalid username.", http.StatusBadRequest)
		return
	}
	// applyPlayerParams already called in dispatch before cache key is built.
	// If a new handler bypasses dispatch, params will not be rewritten — call applyPlayerParams here.
	priority := r.URL.Query().Get("priority")
	if _, ok := s.svc.Order(priority); !ok {
		http.Error(w, priorityHelp, http.StatusBadRequest)
		return
	}
	switch t := t.(type) {
	case skintype.Renderer:
		s.serveImage(w, r, t, player, sizeSeg, priority)
	case skintype.Page:
		s.servePage(w, r, t, player, priority)
	}
}

// resolve finds the skin. A player nobody knows gets the default skin (or 404 with ?default=404).
// When sources are only unavailable the default skin is served but marked degraded, and
// ?default=404 answers 503 instead of claiming the player doesn't exist.
func (s *Server) resolve(w http.ResponseWriter, r *http.Request, player, priority string) (sk *skin.Skin, degraded, ok bool) {
	res := s.svc.Lookup(r.Context(), player, priority)
	if res.Status == service.Found && res.Skin != nil {
		return res.Skin, false, true
	}
	if r.URL.Query().Get("default") == "404" {
		if res.Status == service.Unavailable {
			w.Header().Set("Retry-After", "20")
			http.Error(w, "Skin sources are temporarily unavailable.", http.StatusServiceUnavailable)
		} else {
			http.Error(w, "Player not found.", http.StatusNotFound)
		}
		return nil, false, false
	}
	return s.svc.Default(), res.Status == service.Unavailable, true
}

func cacheControl(degraded bool) string {
	if degraded {
		return "public, max-age=20"
	}
	return "public, max-age=300, s-maxage=900, stale-while-revalidate=600"
}

// renderKey canonicalizes the path case (player names are case-insensitive) but keeps query
// case: param names are case-sensitive to handlers, so ?SIZE=64 must not share ?size=64.
func renderKey(r *http.Request) string {
	return strings.ToLower(r.URL.Path) + "?" + r.URL.Query().Encode()
}

func (s *Server) servePage(w http.ResponseWriter, r *http.Request, p skintype.Page, player, priority string) {
	var sk *skin.Skin
	if p.NeedsSkin() {
		var degraded, ok bool
		if sk, degraded, ok = s.resolve(w, r, player, priority); !ok {
			return
		}
		w.Header().Set("Cache-Control", cacheControl(degraded))
	}
	p.Serve(w, r, player, sk)
}

func badRequest(w http.ResponseWriter, msg string) { http.Error(w, msg, http.StatusBadRequest) }

func (s *Server) serveImage(w http.ResponseWriter, r *http.Request, rd skintype.Renderer, player, sizeSeg, priority string) {
	began := time.Now()
	q := r.URL.Query()

	size := parseSize(q, sizeSeg, rd.DefaultSize())
	if size < minSize || size > maxSize {
		badRequest(w, "Size must be between 8 and 512.")
		return
	}

	scale, dx, dy, err := parseFrame(q.Get)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	render, err := rd.Prepare(skintype.Params{Q: q})
	if err != nil {
		badRequest(w, err.Error())
		return
	}

	key := renderKey(r)
	if img, ok := s.renders.Get(key); ok && s.renderCurrent(img, player, priority) {
		d := time.Since(began)
		metrics.ObservePhase("image:cache_hit", d)
		w.Header().Set("Server-Timing", timing(map[string]time.Duration{"cache": d}))
		writeImage(w, r, img, false)
		return
	}

	lookupStart := time.Now()
	sk, degraded, ok := s.resolve(w, r, player, priority)
	if !ok {
		return
	}
	lookup := time.Since(lookupStart)

	// Iso 3D types can draw the player's cape; nil (cape=0, none, or lookup failure) keeps the skin-only render.
	if ca, ok := rd.(skintype.CapeAware); ok {
		cape, capeDegraded := s.capeForRender(r, player, priority)
		if capeDegraded {
			degraded = true
		} else if cape != nil {
			if rf, err := ca.PrepareCape(skintype.Params{Q: q}, cape); err == nil {
				render = rf
			}
		}
	}

	var drawn time.Duration
	queueStart := time.Now()
	data, err := s.sched.run(r.Context(), key, func() ([]byte, error) {
		t := time.Now()
		defer func() { drawn = time.Since(t) }()
		return renderPNG(rd, render, sk, q.Get("model"), size, scale, dx, dy)
	})
	// The queue is the time spent waiting for a render slot; a request that shared another's
	// render (drawn == 0) waited for that render instead.
	queued := time.Since(queueStart) - drawn
	switch {
	case errors.Is(err, errBusy):
		w.Header().Set("Retry-After", strconv.Itoa(s.cfg.RenderRetryAfterSeconds))
		http.Error(w, "The server is busy rendering. Try again shortly.", http.StatusServiceUnavailable)
		return
	case err != nil:
		if r.Context().Err() == nil {
			http.Error(w, "Render failed.", http.StatusInternalServerError)
		}
		return
	}

	metrics.ObservePhase("image:lookup", lookup)
	metrics.ObservePhase("image:queue", queued)
	if drawn > 0 {
		metrics.ObservePhase("image:render:"+rd.Name(), drawn)
	}
	metrics.ObservePhase("image:total", time.Since(began))
	w.Header().Set("Server-Timing", timing(map[string]time.Duration{"lookup": lookup, "queue": queued, "render": drawn, "total": time.Since(began)}))

	sum := sha256.Sum256(data)
	img := rendered{data, `"` + hex.EncodeToString(sum[:8]) + `"`, sk}
	// A fallback image drawn because the sources were down must not be remembered as the player's avatar.
	if !degraded {
		s.renders.Set(key, img, 5*time.Minute)
	}
	writeImage(w, r, img, degraded)
}

// timing formats phases for the Server-Timing header, which browsers show in their network panel.
func timing(m map[string]time.Duration) string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, fmt.Sprintf("%s;dur=%.1f", n, float64(m[n].Microseconds())/1000))
	}
	return strings.Join(parts, ", ")
}

// renderCurrent reports whether a cached image still matches the skin the service holds,
// so a refreshed skin replaces its renders at once instead of when their own TTL ends.
func (s *Server) renderCurrent(img rendered, player, priority string) bool {
	cur, ok := s.svc.Peek(player, priority)
	if !ok || img.src == nil {
		return true
	}
	return bytes.Equal(cur.PNG, img.src.PNG)
}

func writeImage(w http.ResponseWriter, r *http.Request, img rendered, degraded bool) {
	h := w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", cacheControl(degraded))
	h.Set("ETag", img.etag)
	if match := r.Header.Get("If-None-Match"); match != "" {
		for _, m := range strings.Split(match, ",") {
			if strings.TrimSpace(m) == img.etag || strings.TrimSpace(m) == "*" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
	}
	w.Write(img.png)
}

// parseFrame reads ?scale= (0.1 to 4) and ?x= / ?y= (whole pixels, -2048 to 2048).
func parseFrame(get func(string) string) (scale float64, dx, dy int, err error) {
	scale = 1
	if raw := get("scale"); raw != "" {
		v, perr := strconv.ParseFloat(raw, 64)
		if perr != nil || v != v || v < minScale || v > maxScale {
			return 0, 0, 0, fmt.Errorf("Invalid scale. Use a number from %g to %g.", minScale, maxScale)
		}
		scale = v
	}
	off := func(name string) (int, error) {
		raw := get(name)
		if raw == "" {
			return 0, nil
		}
		v, perr := strconv.Atoi(raw)
		if perr != nil || v < -maxOffset || v > maxOffset {
			return 0, fmt.Errorf("Invalid %s. Use a whole number of pixels from -%d to %d.", name, maxOffset, maxOffset)
		}
		return v, nil
	}
	if dx, err = off("x"); err != nil {
		return
	}
	dy, err = off("y")
	return
}

// parseSize reads the size from the path segment (/avatar/name/128.png) or ?size=; 0 when invalid.
func parseSize(q url.Values, sizeSeg string, def int) int {
	raw := q.Get("size")
	if sizeSeg != "" {
		raw = strings.TrimSuffix(sizeSeg, ".png")
	} else if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}

// renderPNG draws and frames one image and encodes it. ?model wins over the source's
// metadata, which wins over the texture itself.
func renderPNG(rd skintype.Renderer, render skintype.RenderFunc, sk *skin.Skin, model string, size int, scale float64, dx, dy int) ([]byte, error) {
	smooth := false
	if sm, ok := rd.(skintype.Smooth); ok {
		smooth = sm.Smooth()
	}
	slim := sk.Slim || sk.LooksSlim()
	if m := skin.ParseModel(model); m != nil {
		slim = *m
	}
	renderSize := size
	if smooth && scale > 1 {
		renderSize = int(min(2048, float64(size)*scale+0.999))
	}
	img := render(sk, slim, renderSize)
	cw, ch := img.Bounds().Dx(), img.Bounds().Dy()
	if smooth {
		cw, ch = max(size, 64), max(size, 64)
	}
	if scale != 1 || dx != 0 || dy != 0 || cw != img.Bounds().Dx() || ch != img.Bounds().Dy() {
		img = imgutil.Reframe(img, cw, ch, scale, dx, dy, smooth)
	}
	var buf bytes.Buffer
	if err := imgutil.EncodePNG(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// applyPlayerParams handles per-player exceptions written in the URL itself: "@name.param=value"
// and brace blocks "@Name{k=v,k=v}" (comma-separated; blocks may be concatenated, e.g.
// "@Notch{type=bust,view=front,size=120}@jeb_{type=drops,size=82}" as bare query keys).
// One URL template can carry the default settings plus exceptions, e.g.
//
//	/bust/{player}?scale=1&@Notch.scale=2&@jeb_.priority=32
//
// For the matching player (case-insensitive) the exception replaces the plain parameter; for everyone
// else it is dropped. It runs before the cache key is built, so the key holds the effective settings.
func (s *Server) applyPlayerParams(r *http.Request, player string) {
	q := r.URL.Query()
	changed := applyBraceBlocks(q, player)
	for k, v := range q {
		if !strings.HasPrefix(k, "@") {
			continue
		}
		changed = true
		delete(q, k)
		name, param, ok := strings.Cut(k[1:], ".")
		if ok && param != "" && strings.EqualFold(name, player) {
			q[param] = v
		}
	}
	if changed {
		r.URL.RawQuery = q.Encode()
	}
}

// blockRe matches one brace block "@Name{body}" (no nested braces). Bodies are comma-separated k=v pairs.
// The name mirrors the dot syntax: any text except braces, capped at 36 runes like the API's name limit.
// The regex allows more bytes (to accommodate multi-byte runes); rune count is enforced in applyBraceBlocks.
var blockRe = regexp.MustCompile(`@([^{}]{1,144})\{([^{}]*)\}`)

// applyBraceBlocks expands brace blocks written as bare query keys: pairs land on the query only for
// the matching player (case-insensitive), and every block key is removed either way. It reports
// whether the query changed.
func applyBraceBlocks(q url.Values, player string) bool {
	changed := false
	for k, vs := range q {
		if !strings.Contains(k, "{") {
			continue
		}
		changed = true
		delete(q, k)
		// url.ParseQuery cut the block at its first "=", e.g. key "@Notch{type" value "bust,...".
		// Multiple "&"-separated blocks cut to the same key stack their values in vs; each must
		// be re-joined so later blocks can override earlier pairs.
		for _, v := range vs {
			full := k + "=" + v
			for _, m := range blockRe.FindAllStringSubmatch(full, -1) {
				if utf8.RuneCountInString(m[1]) > 36 {
					continue
				}
				if !strings.EqualFold(m[1], player) {
					continue
				}
				for _, pair := range strings.Split(m[2], ",") {
					name, val, ok := strings.Cut(pair, "=")
					if ok && name != "" && val != "" {
						q[name] = []string{val}
					}
				}
			}
		}
	}
	return changed
}
