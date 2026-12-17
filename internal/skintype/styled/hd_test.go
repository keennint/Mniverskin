package styled

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/url"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

func upscale(t *testing.T, s *skin.Skin, k int) *skin.Skin {
	b := s.Image.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx()*k, b.Dy()*k))
	for y := 0; y < out.Rect.Dy(); y++ {
		for x := 0; x < out.Rect.Dx(); x++ {
			out.SetNRGBA(x, y, s.Image.NRGBAAt(x/k, y/k))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		t.Fatal(err)
	}
	h, err := skin.Decode(buf.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// A skin that is a plain upscale of a vanilla one must keep the vanilla look.
// Pixels may differ where the style subsamples (every Nth source row), so allow a small share.
func TestHDMatchesVanilla(t *testing.T) {
	s, _ := skin.Decode(assets.Steve, false)
	h := upscale(t, s, 4)
	if h.K != 4 {
		t.Fatalf("K = %d, want 4", h.K)
	}
	for _, name := range []string{"mini", "drops"} {
		r, _ := skintype.Get(name)
		for _, q := range []string{"", "view=back", "mirror=left"} {
			v, _ := url.ParseQuery(q)
			f, err := r.(skintype.Renderer).Prepare(skintype.Params{Q: v})
			if err != nil {
				t.Fatal(err)
			}
			for _, slim := range []bool{false, true} {
				a, b := f(s, slim, 256), f(h, slim, 256)
				diff, edge := 0, 0
				for i := 0; i < len(a.Pix); i += 4 {
					if a.Pix[i+3] != b.Pix[i+3] {
						edge++
					}
					if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] {
						diff++
					}
				}
				if share := float64(edge) / float64(len(a.Pix)/4); share > 0.05 {
					t.Errorf("%s %q slim=%v: %.1f%% of silhouette pixels differ", name, q, slim, share*100)
				}
				if share := float64(diff) / float64(len(a.Pix)/4); share > 0.15 {
					t.Errorf("%s %q slim=%v: %.1f%% of pixels differ from vanilla", name, q, slim, share*100)
				}
			}
		}
	}
}

// HD detail must reach the output: a red 2x2 patch off the block centre of the face disappears
// when an HD skin is reduced to the vanilla grid first.
func TestHDDetailSurvives(t *testing.T) {
	s, _ := skin.Decode(assets.Steve, false)
	h := upscale(t, s, 4)
	for y := 10 * 4; y < 10*4+2; y++ {
		for x := 10 * 4; x < 10*4+2; x++ {
			h.Image.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 255})
		}
	}
	for _, name := range []string{"mini", "drops"} {
		r, _ := skintype.Get(name)
		f, _ := r.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
		img := f(h, false, 512)
		red := 0
		for i := 0; i < len(img.Pix); i += 4 {
			if img.Pix[i] == 255 && img.Pix[i+1] == 0 && img.Pix[i+2] == 0 {
				red++
			}
		}
		if red == 0 {
			t.Errorf("%s: HD detail was lost", name)
		}
	}
}
