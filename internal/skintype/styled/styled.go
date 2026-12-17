// Package styled holds flat pixel-art styles: mini (chibi) and drops.
package styled

import (
	"image"
	"image/color"
	"math"

	"skinapi/internal/imgutil"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

func init() {
	skintype.Register(mini{})
	skintype.Register(drops{})
}

// ---- shared 16x32 composition ----

func compose(s *skin.Skin, slim, back bool, o skintype.Layers) *image.NRGBA {
	k := s.K
	c := imgutil.New(16*k, 32*k)
	b := s.Image.Bounds()
	legacy := s.Legacy()
	aw := 4
	if slim {
		aw = 3
	}
	draw := func(sx, sy, w, h, dx, dy int, flip bool) {
		if (sx+w)*k > b.Dx() || (sy+h)*k > b.Dy() {
			return
		}
		p := imgutil.Crop(s.Image, sx*k, sy*k, w*k, h*k)
		if flip {
			p = imgutil.FlipH(p)
		}
		imgutil.Over(c, p, dx*k, dy*k)
	}
	off := 0
	if slim {
		off = 1
	}

	if !back {
		draw(8, 8, 8, 8, 4, 0, false)
		if o.Hat && !s.HatFullyOpaque() {
			draw(40, 8, 8, 8, 4, 0, false)
		}
		draw(20, 20, 8, 12, 4, 8, false)
		if !legacy && o.Jacket {
			draw(20, 36, 8, 12, 4, 8, false)
		}
		draw(44, 20, aw, 12, off, 8, false)
		if !legacy && o.RightSleeve {
			draw(44, 36, aw, 12, off, 8, false)
		}
		if legacy {
			draw(44, 20, aw, 12, 12, 8, true)
		} else {
			draw(36, 52, aw, 12, 12, 8, false)
			if o.LeftSleeve {
				draw(52, 52, aw, 12, 12, 8, false)
			}
		}
		draw(4, 20, 4, 12, 4, 20, false)
		if !legacy && o.RightPants {
			draw(4, 36, 4, 12, 4, 20, false)
		}
		if legacy {
			draw(4, 20, 4, 12, 8, 20, true)
		} else {
			draw(20, 52, 4, 12, 8, 20, false)
			if o.LeftPants {
				draw(4, 52, 4, 12, 8, 20, false)
			}
		}
		return c
	}

	draw(24, 8, 8, 8, 4, 0, false)
	if o.Hat {
		draw(56, 8, 8, 8, 4, 0, false)
	}
	draw(32, 20, 8, 12, 4, 8, false)
	if !legacy && o.Jacket {
		draw(32, 36, 8, 12, 4, 8, false)
	}
	rightArmX := 40 + 8 + aw
	if legacy {
		draw(rightArmX, 20, aw, 12, off, 8, true)
	} else {
		draw(32+8+aw, 52, aw, 12, off, 8, false)
		if o.LeftSleeve {
			draw(48+8+aw, 52, aw, 12, off, 8, false)
		}
	}
	draw(rightArmX, 20, aw, 12, 12, 8, false)
	if !legacy && o.RightSleeve {
		draw(rightArmX, 36, aw, 12, 12, 8, false)
	}
	if legacy {
		draw(12, 20, 4, 12, 4, 20, true)
	} else {
		draw(28, 52, 4, 12, 4, 20, false)
		if o.LeftPants {
			draw(12, 52, 4, 12, 4, 20, false)
		}
	}
	draw(12, 20, 4, 12, 8, 20, false)
	if !legacy && o.RightPants {
		draw(12, 36, 4, 12, 8, 20, false)
	}
	return c
}

// prepare reads the options common to mini and drops. invertMirror flips unless mirror=left.
func prepare(p skintype.Params) (back, flip bool, o skintype.Layers, err error) {
	var mirrorLeft bool
	if back, mirrorLeft, err = p.ViewMirror(); err != nil {
		return
	}
	if o, err = p.Layers(); err != nil {
		return
	}
	return back, mirrorLeft, o, nil
}

// ---- mini: full-size head on a half-size body ----

type mini struct{}

func (mini) Name() string     { return "mini" }
func (mini) DefaultSize() int { return 128 }
func (mini) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, o, err := prepare(p)
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		full := compose(s, slim, back, o)
		k := s.K
		c := imgutil.New(10*k, 20*k)
		put := func(x, y, w, h, tw, th, dx, dy int) {
			imgutil.Over(c, imgutil.Box(imgutil.Crop(full, x*k, y*k, w*k, h*k), tw*k, th*k), dx*k, dy*k)
		}
		aw, off := 4, 0
		if slim {
			aw, off = 3, 1
		}
		put(4, 0, 8, 8, 8, 8, 1, 1)
		put(4, 8, 8, 12, 4, 6, 3, 9)
		put(off, 8, aw, 12, 2, 6, 1, 9)
		put(12, 8, aw, 12, 2, 6, 7, 9)
		put(4, 20, 4, 12, 2, 4, 3, 15)
		put(8, 20, 4, 12, 2, 4, 5, 15)
		out := imgutil.Square(c, size)
		if mirror {
			out = imgutil.FlipH(out)
		}
		return out
	}, nil
}

// ---- drops ----
// Port of the mc-tools.net avatar maker algorithm.

const (
	dropsW      = 28
	dropsH      = 32
	dropsFigure = 0.88
)

type drops struct{}

func (drops) Name() string     { return "drops" }
func (drops) DefaultSize() int { return 128 }
func (drops) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirrorLeft, o, err := prepare(p)
	if err != nil {
		return nil, err
	}
	outline := p.Flag("outline", true) // outline=0 or off drops the darkened edges
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		out := renderDrops(s, size, slim, o, back, outline)
		// Drops is drawn facing the other way, so its flip is inverted.
		if !mirrorLeft {
			out = imgutil.FlipH(out)
		}
		return out
	}, nil
}

func shade(c color.NRGBA, f float64) color.NRGBA {
	if f == 1 {
		return c
	}
	r := func(v uint8) uint8 { return uint8(math.Round(float64(v) * f)) }
	return color.NRGBA{r(c.R), r(c.G), r(c.B), c.A}
}

func renderDrops(s *skin.Skin, size int, slim bool, opt skintype.Layers, back, outline bool) *image.NRGBA {
	// The grid has k x k sub-cells per drops cell, sampled from the k x k HD blocks of the
	// skin, so HD detail survives. For k=1 this is the plain 28x32 grid.
	k := s.K
	gw, gh := dropsW*k, dropsH*k
	legacy := s.Legacy()
	g := make([]color.NRGBA, gw*gh)
	// On HD skins, below the head the skin is read at mini's body pixel size: each 2x2 block of
	// skin pixels is averaged into one. Vanilla 64x32 and 64x64 skins are left as they are.
	body := s.Image
	if k > 1 {
		body = halfRes(s.Image, k, 16*k)
	}
	px := func(x, y int) color.NRGBA {
		if y >= 16*k {
			return body.NRGBAAt(x, y)
		}
		return s.Image.NRGBAAt(x, y)
	}
	set := func(x, y int, c color.NRGBA) {
		if x >= 0 && y >= 0 && x < gw && y < gh {
			g[y*gw+x] = c
		}
	}
	get := func(x, y int) color.NRGBA { return g[y*gw+x] }

	// Coordinates are in vanilla cells and vanilla skin pixels; k scales them to sub-cells.
	fill := func(c0, r0, c1, r1, sx0, sy0, sx1, sy1 int, factor float64, flip, overlay bool) {
		dw, dh, sw, sh := c1-c0, r1-r0, sx1-sx0, sy1-sy0
		for dy := 0; dy < dh*k; dy++ {
			for dx := 0; dx < dw*k; dx++ {
				sd := dx
				if flip {
					sd = dw*k - 1 - dx
				}
				p := px(sx0*k+sd*sw/dw, sy0*k+dy*sh/dh)
				if overlay && p.A == 0 {
					continue
				}
				set(c0*k+dx, r0*k+dy, shade(p, factor))
			}
		}
	}
	fillFace := func(c0, r0, c1, r1, sx0, sy0, sy1 int, overlay bool) {
		widths := [8]int{2, 2, 2, 1, 1, 2, 2, 2}
		dh, sh := r1-r0, sy1-sy0
		cum := 0
		for i := 0; i < 8; i++ {
			w := widths[i]
			for sub := 0; sub < w*k; sub++ {
				sx := (sx0+i)*k + sub/w
				for dy := 0; dy < dh*k; dy++ {
					p := px(sx, sy0*k+dy*sh/dh)
					if overlay && p.A == 0 {
						continue
					}
					set(c0*k+cum*k+sub, r0*k+dy, p)
				}
			}
			cum += w
		}
	}
	edge := func(c0, r0, c1, r1 int) {
		const f = 0.7
		for t := 0; t < k; t++ {
			for x := c0 * k; x < c1*k; x++ {
				set(x, r0*k+t, shade(get(x, r0*k+t), f))
				set(x, r1*k-1-t, shade(get(x, r1*k-1-t), f))
			}
			for y := (r0 + 1) * k; y < (r1-1)*k; y++ {
				set(c0*k+t, y, shade(get(c0*k+t, y), f))
				set(c1*k-1-t, y, shade(get(c1*k-1-t, y), f))
			}
		}
	}

	aw := 4
	if slim {
		aw = 3
	}
	pick := func(cond bool, a, b int) int {
		if cond {
			return a
		}
		return b
	}
	fw := pick(back, aw, 4)
	rArmX := pick(back, 40+8+aw, 44)
	lArmX := pick(back, 32+8+aw, 36)
	lSleeveX := pick(back, 48+8+aw, 52)
	rLegX := pick(back, 12, 4)
	lLegX := pick(back, 28, 20)
	lPantsX := pick(back, 12, 4)
	torsoX := pick(back, 32, 20)
	faceX := pick(back, 24, 8)
	hatFaceX := pick(back, 56, 40)
	sideX := pick(back, 0, 16)
	hatSideX := pick(back, 32, 48)

	limb := func(c0, c1, r0, rMain, rEnd, sx, sw, sy int, flip, overlay bool) {
		const h = 12
		fill(c0, r0, c1, rMain, sx, sy, sx+sw, sy+h-1, 1, flip, overlay)
		fill(c0, rMain, c1, rEnd, sx, sy+h-1, sx+sw, sy+h, 1, flip, overlay)
	}

	// Base layer
	fillFace(2, 5, 16, 21, faceX, 8, 16, false)
	fill(16, 5, 24, 21, sideX, 8, sideX+8, 16, 0.78, false, false)
	fill(6, 21, 17, 25, torsoX, 20, torsoX+8, 32, 1, false, false)
	if !back {
		limb(3, 6, 21, 25, 26, rArmX, fw, 20, false, false)
		if legacy {
			limb(17, 24, 21, 25, 26, rArmX, fw, 20, true, false)
		} else {
			limb(17, 24, 21, 25, 26, lArmX, fw, 52, false, false)
		}
	} else {
		if legacy {
			limb(3, 6, 21, 25, 26, rArmX, fw, 20, true, false)
		} else {
			limb(3, 6, 21, 25, 26, lArmX, fw, 52, false, false)
		}
		limb(17, 24, 21, 25, 26, rArmX, fw, 20, false, false)
	}
	for cy := 21 * k; cy < 26*k; cy++ {
		for cx := 21 * k; cx < 24*k; cx++ {
			set(cx, cy, shade(get(cx, cy), 0.88))
		}
	}

	if !back {
		limb(6, 12, 25, 27, 28, rLegX, 4, 20, false, false)
		if legacy {
			limb(12, 17, 25, 27, 28, rLegX, 4, 20, true, false)
		} else {
			limb(12, 17, 25, 27, 28, lLegX, 4, 52, false, false)
		}
	} else {
		if legacy {
			limb(6, 12, 25, 27, 28, rLegX, 4, 20, true, false)
		} else {
			limb(6, 12, 25, 27, 28, lLegX, 4, 52, false, false)
		}
		limb(12, 17, 25, 27, 28, rLegX, 4, 20, false, false)
	}
	// Outer side of each leg: the right leg's right face, the left leg's left face.
	legSide := func(c0, c1 int, leftLeg, overlay bool) {
		sx, sy := 0, 20
		if overlay {
			sy = 36
		}
		if leftLeg {
			switch {
			case legacy:
				sx = 8
			case overlay:
				sx, sy = 8, 52
			default:
				sx, sy = 24, 52
			}
		}
		fill(c0, 26, c1, 27, sx, sy, sx+4, sy+11, 0.82, false, overlay)
		fill(c0, 27, c1, 28, sx, sy+11, sx+4, sy+12, 0.82, false, overlay)
	}
	// Only the strip at columns 17-19 is drawn: the left leg in front view, the right leg in back view.
	legSide(17, 19, !back, false)

	if outline {
		edge(2, 5, 16, 21)
		edge(16, 5, 24, 21)
		edge(3, 21, 6, 26)
		edge(17, 21, 24, 26)
		edge(6, 25, 12, 28)
		edge(12, 25, 17, 28)
	}

	// Second layers
	if opt.Hat && !s.HatFullyOpaque() {
		fillFace(2, 5, 16, 21, hatFaceX, 8, 16, true)
		// Vanilla skins draw the hat side one cell to the right of the head side, as the
		// minecraftmaps.com avatar maker does. HD skins are aligned instead, so an opaque base
		// side does not show as a dark line next to it.
		hs := 17
		if k > 1 {
			hs = 16
		}
		fill(hs, 5, hs+8, 21, hatSideX, 8, hatSideX+8, 16, 0.78, false, true)
	}
	if opt.Jacket {
		fill(6, 21, 17, 25, torsoX, 36, torsoX+8, 48, 1, false, true)
	}
	rSleeve := func(c0, c1 int) {
		if opt.RightSleeve {
			limb(c0, c1, 21, 25, 26, rArmX, fw, 36, false, true)
		}
	}
	lSleeve := func(c0, c1 int) {
		if !opt.LeftSleeve {
			return
		}
		if legacy {
			limb(c0, c1, 21, 25, 26, rArmX, fw, 36, true, true)
		} else {
			limb(c0, c1, 21, 25, 26, lSleeveX, fw, 52, false, true)
		}
	}
	rPants := func(c0, c1 int) {
		if opt.RightPants {
			limb(c0, c1, 25, 27, 28, rLegX, 4, 36, false, true)
		}
	}
	lPants := func(c0, c1 int) {
		if !opt.LeftPants {
			return
		}
		if legacy {
			limb(c0, c1, 25, 27, 28, rLegX, 4, 36, true, true)
		} else {
			limb(c0, c1, 25, 27, 28, lPantsX, 4, 52, false, true)
		}
	}
	if !back {
		rSleeve(3, 6)
		lSleeve(17, 24)
		rPants(6, 12)
		lPants(12, 17)
	} else {
		lSleeve(3, 6)
		rSleeve(17, 24)
		lPants(6, 12)
		rPants(12, 17)
	}

	if (!back && opt.LeftPants) || (back && opt.RightPants) {
		legSide(17, 19, !back, true)
	}

	scale := float64(size) * dropsFigure / float64(gh)
	startX, startY := (float64(size)-float64(gw)*scale)/2, (float64(size)-float64(gh)*scale)/2
	img := imgutil.New(size, size)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			gx := int(math.Floor((float64(x) + 0.5 - startX) / scale))
			gy := int(math.Floor((float64(y) + 0.5 - startY) / scale))
			if gx >= 0 && gy >= 0 && gx < gw && gy < gh {
				img.SetNRGBA(x, y, g[gy*gw+gx])
			}
		}
	}
	return img
}

// halfRes returns a copy of img from row y0 down in which every aligned block of 2k x 2k
// pixels (2 x 2 vanilla skin pixels) is replaced by its alpha-weighted average.
func halfRes(img *image.NRGBA, k, y0 int) *image.NRGBA {
	b := img.Bounds()
	out := image.NewNRGBA(b)
	n := 2 * k
	for by := y0; by < b.Max.Y; by += n {
		for bx := b.Min.X; bx < b.Max.X; bx += n {
			var r, g, bl, a, cnt int
			for y := by; y < min(by+n, b.Max.Y); y++ {
				for x := bx; x < min(bx+n, b.Max.X); x++ {
					p := img.NRGBAAt(x, y)
					r += int(p.R) * int(p.A)
					g += int(p.G) * int(p.A)
					bl += int(p.B) * int(p.A)
					a += int(p.A)
					cnt++
				}
			}
			if a == 0 {
				continue
			}
			c := color.NRGBA{uint8(r / a), uint8(g / a), uint8(bl / a), uint8(a / cnt)}
			for y := by; y < min(by+n, b.Max.Y); y++ {
				for x := bx; x < min(bx+n, b.Max.X); x++ {
					out.SetNRGBA(x, y, c)
				}
			}
		}
	}
	return out
}
