package iso

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"net/url"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

// capeImage returns a 64x32 cape whose outside face (1,1)-(11,17) is a magic color.
func capeImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 1; y < 17; y++ {
		for x := 1; x < 11; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 255, A: 255})
		}
	}
	return img
}

func bodyKind() kind { return kind{"isobody", 256, isoBody, isoAzim, isoElev} }
func bustKind() kind { return kind{"isobust", 256, isoBust, isoAzim, isoElev} }
func headKind() kind { return kind{"isohead", 256, head, isoAzim, isoElev} }
func pfpKind() kind  { return kind{"3dpfp", 256, bigHead, camAzim, camElev} }
func backView() skintype.Params {
	return skintype.Params{Q: url.Values{"yaw": {"180"}}} // camera behind: the cape fills the view
}

// The cape box must crop its height and UV region to keep, like every other part:
// isobust gets the top half (spans y 16..24, top at the shoulders), isobody and
// 3dpfp (bigHead) keep the full 16-tall cape.
func TestCapeBoxCropsOnKeep(t *testing.T) {
	height := func(g *geometry) float64 {
		lo, hi := g.pos[1], g.pos[1]
		for i := 4; i < len(g.pos); i += 3 {
			lo, hi = math.Min(lo, g.pos[i]), math.Max(hi, g.pos[i])
		}
		return hi - lo
	}
	for _, tc := range []struct {
		name string
		g    *geometry
		want float64
	}{
		{"capeBox keep=1", capeBox(1), 16},
		{"capeBox keep=0.5", capeBox(0.5), 8},
		{"isobust", capePart(isoBust).g, 8},
		{"isobody", capePart(isoBody).g, 16},
		{"3dpfp", capePart(bigHead).g, 16},
	} {
		if h := height(tc.g); h != tc.want {
			t.Fatalf("%s: cape box height %v, want %v", tc.name, h, tc.want)
		}
	}
}

func TestCapeRendersAndRemoves(t *testing.T) {
	cape := capeImage()
	// 3dpfp (bigHead) has a torso, so it gets a cape too.
	for _, k := range []kind{bodyKind(), bustKind(), pfpKind()} {
		p := backView()
		with, err := k.PrepareCape(p, cape)
		if err != nil {
			t.Fatal(err)
		}
		without, err := k.PrepareCape(p, nil)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := k.Prepare(p)
		if err != nil {
			t.Fatal(err)
		}
		wi := with(steve(), false, 256)
		wo := without(steve(), false, 256)
		pl := plain(steve(), false, 256)
		if bytes.Equal(wi.Pix, wo.Pix) {
			t.Fatalf("%s: cape render identical to skin-only render", k.name)
		}
		if !bytes.Equal(wo.Pix, pl.Pix) {
			t.Fatalf("%s: nil cape must be byte-identical to Prepare", k.name)
		}
		if !hasMagenta(wi) {
			t.Fatalf("%s: cape outside face color not found in the render", k.name)
		}
	}
}

// cape=0 must remove the cape at the renderer level, even when a cape image is handed over.
func TestCapeFlagZeroDelegates(t *testing.T) {
	cape := capeImage()
	for _, k := range []kind{bodyKind(), bustKind(), pfpKind()} {
		off := skintype.Params{Q: url.Values{"yaw": {"180"}, "cape": {"0"}}}
		with, _ := k.PrepareCape(off, cape)
		plain, _ := k.Prepare(backView())
		if !bytes.Equal(with(steve(), false, 256).Pix, plain(steve(), false, 256).Pix) {
			t.Fatalf("%s: cape=0 must render skin-only", k.name)
		}
	}
}

// isohead (head mode) has no torso to hang a cape on: same output with or without one.
// 3dpfp (bigHead) DOES have a torso and is tested in TestCapeRendersAndRemoves.
func TestCapeIgnoredOnHeadModes(t *testing.T) {
	k := headKind()
	with, _ := k.PrepareCape(backView(), capeImage())
	plain, _ := k.Prepare(backView())
	if !bytes.Equal(with(steve(), false, 256).Pix, plain(steve(), false, 256).Pix) {
		t.Fatal("isohead must render identically with and without a cape")
	}
}

// hasMagenta finds the cape's test color after raster shading (channels are multiplied
// by the face shade, 0.5..1.05), so the exact RGBA won't survive: R==B>120, G≈0.
func hasMagenta(img *image.NRGBA) bool {
	for i := 0; i+3 < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if r > 120 && b == r && g < 20 && a > 120 {
			return true
		}
	}
	return false
}

// steve returns the bundled skin as a *skin.Skin for render calls.
func steve() *skin.Skin {
	s, err := skin.Decode(assets.Steve, false)
	if err != nil {
		panic(err)
	}
	return s
}
