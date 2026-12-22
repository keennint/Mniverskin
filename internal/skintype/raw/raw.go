// Package raw serves the unmodified skin texture: /skin/{player} and /download/{player}.
package raw

import (
	"mime"
	"net/http"
	"unicode"

	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

func init() {
	skintype.Register(page{"skin", false})
	skintype.Register(page{"download", true})
}

type page struct {
	name     string
	download bool
}

func (p page) Name() string    { return p.name }
func (p page) NeedsSkin() bool { return true }

func (p page) Serve(w http.ResponseWriter, _ *http.Request, player string, s *skin.Skin) {
	h := w.Header()
	h.Set("Content-Type", "image/png")
	if p.download {
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": player + ".png"}))
	} else {
		// Lets clients such as the 3D viewer pick the right arm width instead of guessing from pixels.
		model := "classic"
		if s.Slim || s.LooksSlim() {
			model = "slim"
		}
		h.Set("X-Skin-Model", model)
	}
	w.Write(s.PNG)
}

func (p page) Metadata() skintype.RendererMeta {
	commonParams := []skintype.ParamMeta{
		{Name: "model", Kind: "sel", Opts: []string{"slim", "classic"}, Types: []string{p.name}, Vals: "slim, classic", Doc: "Override the detected arm model."},
	}
	desc := "Raw skin texture (64x32 or 64x64)."
	if p.download {
		desc = "Raw skin texture as a file download."
	}
	return skintype.RendererMeta{
		Name:        p.name,
		Label:       string(unicode.ToTitle(rune(p.name[0]))) + p.name[1:],
		DefaultSize: 64,
		Desc:        desc,
		Params:      commonParams,
	}
}
