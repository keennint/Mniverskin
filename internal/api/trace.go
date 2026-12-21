package api

import (
	"context"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"

	"skinapi/internal/service"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

// trace runs one uncached lookup and reports what every provider did and when. It powers the
// live view in the docs page and never stores its result.
func (s *Server) trace(w http.ResponseWriter, r *http.Request) {
	player := r.PathValue("player")
	if utf8.RuneCountInString(player) > 36 || !usernameRe.MatchString(player) {
		http.Error(w, "Invalid username.", http.StatusBadRequest)
		return
	}
	s.applyPlayerParams(r, player)
	priority := r.URL.Query().Get("priority")
	if _, ok := s.svc.Order(priority); !ok {
		http.Error(w, priorityHelp, http.StatusBadRequest)
		return
	}
	select {
	case s.traceSlots <- struct{}{}:
		defer func() { <-s.traceSlots }()
	default:
		http.Error(w, "Too many traces running, try again shortly.", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	res, sk := s.svc.Trace(ctx, player, priority)
	if !s.metricsAuth(r) {
		for i := range res.Events {
			res.Events[i].Error = "" // upstream error strings can contain internal URLs
		}
	}
	out := traceResponse{TraceResult: res}
	if sk != nil {
		out.Renders = s.timeRenders(ctx, sk)
	}
	writeJSON(w, out)
}

// renderTiming is the cost of drawing one image type from the traced skin at its default size.
type renderTiming struct {
	Type  string  `json:"type"`
	Size  int     `json:"size"`
	Ms    float64 `json:"ms"`
	Bytes int     `json:"bytes"`
	Error string  `json:"error,omitempty"`
}

type traceResponse struct {
	service.TraceResult
	Renders []renderTiming `json:"renders,omitempty"`
}

// timeRenders draws every image type once, one after another, so each number is that type's own
// cost without contention. Each draw goes through the shared render scheduler, so the timed
// renders are bounded by the same concurrency and queue as normal requests; under load a type
// may come back as the queue-full error instead of a measured time.
func (s *Server) timeRenders(ctx context.Context, sk *skin.Skin) []renderTiming {
	var out []renderTiming
	for _, name := range skintype.Names() {
		v, _ := skintype.Get(name)
		rd, ok := v.(skintype.Renderer)
		if !ok {
			continue
		}
		t := renderTiming{Type: name, Size: rd.DefaultSize()}
		start := time.Now()
		render, err := rd.Prepare(skintype.Params{Q: url.Values{}})
		var data []byte
		if err == nil {
			data, err = s.sched.run(ctx, "trace:"+name, func() ([]byte, error) {
				return renderPNG(rd, render, sk, "", t.Size, 1, 0, 0)
			})
		}
		t.Ms = float64(time.Since(start).Microseconds()) / 1000
		t.Bytes = len(data)
		if err != nil {
			t.Error = err.Error()
		}
		out = append(out, t)
	}
	return out
}
