// Package flat holds the 2D pixel skin types: avatar, bust, body and pfp.
package flat

import (
	"image"

	"skinapi/internal/imgutil"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

func init() {
	skintype.Register(avatar{})
	skintype.Register(bust{})
	skintype.Register(body{})
	skintype.Register(pfp{})
}

// part crops a region and draws its second layer (hx, hy) over it when that layer fits.
func part(s *skin.Skin, x, y, w, h, hx, hy int) *image.NRGBA {
	k := s.K
	p := imgutil.Crop(s.Image, x*k, y*k, w*k, h*k)
	b := s.Image.Bounds()
	if (hx+w)*k <= b.Dx() && (hy+h)*k <= b.Dy() {
		imgutil.Over(p, imgutil.Crop(s.Image, hx*k, hy*k, w*k, h*k), 0, 0)
	}
	return p
}

// hatXAt returns the head overlay x, or an out-of-range value to skip it when the
// overlay at the given x is a legacy opaque-black artifact that would black out the face.
// x is the hat region's x coordinate (40 for front, 56 for back on 64-wide skin).
func hatXAt(s *skin.Skin, x int) int {
	if hatFullyOpaqueAt(s, x) {
		return 1 << 20
	}
	return x
}

// hatFullyOpaqueAt checks if the 8x8 hat region at x is fully opaque.
func hatFullyOpaqueAt(s *skin.Skin, x int) bool {
	s = s.Base()
	b := s.Image.Bounds()
	for y := 8; y < 16; y++ {
		for hx := x; hx < x+8; hx++ {
			if hx >= b.Dx() || y >= b.Dy() || s.Image.NRGBAAt(hx, y).A != 255 {
				return false
			}
		}
	}
	return true
}

// ---- avatar: 8x8 face plus hat ----

type avatar struct{}

func (avatar) Name() string     { return "avatar" }
func (avatar) DefaultSize() int { return 64 }
func (avatar) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, err := p.ViewMirror()
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, _ bool, size int) *image.NRGBA {
		// Front face at (8,8), back face at (24,8). Hat front at (40,8), back at (56,8).
		faceX := 8
		hatXPos := 40
		if back {
			faceX = 24
			hatXPos = 56
		}
		img := imgutil.Nearest(part(s, faceX, 8, 8, 8, hatXAt(s, hatXPos), 8), size, size)
		if mirror {
			img = imgutil.FlipH(img)
		}
		return img
	}, nil
}

// ---- body: full front or back ----

type body struct{}

func (body) Name() string     { return "body" }
func (body) DefaultSize() int { return 100 }
func (body) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, err := p.ViewMirror()
	if err != nil {
		return nil, err
	}
	layers, err := p.Layers()
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		img := imgutil.Nearest(skintype.ComposeBody(s, slim, back, layers), size/2, size)
		if mirror {
			img = imgutil.FlipH(img)
		}
		return img
	}, nil
}

// ---- bust: top half of the body ----

type bust struct{}

func (bust) Name() string     { return "bust" }
func (bust) DefaultSize() int { return 100 }
func (bust) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, err := p.ViewMirror()
	if err != nil {
		return nil, err
	}
	layers, err := p.Layers()
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, slim bool, size int) *image.NRGBA {
		full := imgutil.Nearest(skintype.ComposeBody(s, slim, back, layers), 80, 160)
		top := imgutil.Crop(full, 0, 0, full.Bounds().Dx(), full.Bounds().Dy()/2)
		img := imgutil.Nearest(top, size, size)
		if mirror {
			img = imgutil.FlipH(img)
		}
		return img
	}, nil
}

// ---- pfp: stylized 20x20 pixel-art bust ----
// Ported from tinybrickboy/mcskin-api internal/render/render.go Pfp (MIT).

type pfp struct{}

func (pfp) Name() string     { return "pfp" }
func (pfp) DefaultSize() int { return 128 }
func (pfp) Prepare(p skintype.Params) (skintype.RenderFunc, error) {
	back, mirror, err := p.ViewMirror()
	if err != nil {
		return nil, err
	}
	o, err := p.Layers()
	if err != nil {
		return nil, err
	}
	return func(s *skin.Skin, _ bool, size int) *image.NRGBA {
		const dim = 20
		k := s.K
		c := imgutil.New(dim*k, dim*k)
		legacy := s.Legacy()
		blit := func(sx, sy, w, h, dx, dy int) {
			imgutil.Over(c, imgutil.Crop(s.Image, sx*k, sy*k, w*k, h*k), dx*k, dy*k)
		}
		hat := !s.HatFullyOpaque() && o.Hat
		over := !legacy

		if !back {
			blit(8, 9, 7, 7, 8, 4)
			blit(5, 9, 3, 7, 5, 4)
			if legacy {
				blit(44, 20, 3, 7, 12, 13)
			} else {
				blit(36, 52, 3, 7, 12, 13)
			}
			blit(21, 20, 6, 1, 7, 11)
			blit(20, 21, 8, 8, 6, 12)
			blit(44, 20, 3, 7, 5, 13)

			if hat {
				blit(40, 9, 7, 7, 8, 4)
				blit(33, 9, 3, 7, 5, 4)
			}
			if over {
				if o.LeftSleeve {
					blit(52, 52, 3, 7, 12, 13)
				}
				if o.RightSleeve {
					blit(52, 36, 3, 7, 5, 13)
				}
				if o.Jacket {
					blit(20, 37, 8, 8, 6, 12)
					blit(21, 36, 6, 1, 7, 11)
				}
			}
		} else {
			// Seen from behind: the player's left side is on the left of the image.
			blit(24, 9, 7, 7, 8, 4)
			blit(21, 9, 3, 7, 5, 4)
			blit(52, 20, 3, 7, 12, 13)
			blit(33, 20, 6, 1, 7, 11)
			blit(32, 21, 8, 8, 6, 12)
			if legacy {
				blit(52, 20, 3, 7, 5, 13)
			} else {
				blit(44, 52, 3, 7, 5, 13)
			}

			if hat {
				blit(56, 9, 7, 7, 8, 4)
				blit(53, 9, 3, 7, 5, 4)
			}
			if over {
				if o.RightSleeve {
					blit(52, 36, 3, 7, 12, 13)
				}
				if o.LeftSleeve {
					blit(60, 52, 3, 7, 5, 13)
				}
				if o.Jacket {
					blit(32, 37, 8, 8, 6, 12)
					blit(33, 36, 6, 1, 7, 11)
				}
			}
		}

		for y := 0; y < dim*k; y++ {
			for x := 0; x < dim*k; x++ {
				p := c.NRGBAAt(x, y)
				if p.A == 0 {
					continue
				}
				// Position in vanilla pixels, so the diagonal shading looks the same at any resolution.
				k := 1 - (float64(x)+float64(y))/float64(k)*60.0/float64(2*(dim-1))/255
				p.R, p.G, p.B = uint8(float64(p.R)*k), uint8(float64(p.G)*k), uint8(float64(p.B)*k)
				c.SetNRGBA(x, y, p)
			}
		}
		img := imgutil.Nearest(c, size, size)
		if mirror {
			img = imgutil.FlipH(img)
		}
		return img
	}, nil
}
