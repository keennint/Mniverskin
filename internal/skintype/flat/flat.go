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
	if s.HatFullyOpaqueAt(x) {
		return 1 << 20
	}
	return x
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

func (avatar) Metadata() skintype.RendererMeta {
	return skintype.RendererMeta{
		Name:        "avatar",
		Label:       "Avatar",
		DefaultSize: 64,
		Desc:        "Front of the head with the hat layer. Use ?view=back for the back of the head.",
		Params: []skintype.ParamMeta{
			{Name: "size", Kind: "num", Min: 8, Max: 512, Types: []string{"avatar"}, Vals: "8 to 512", Doc: "Output size in pixels (also accepted as a path segment)."},
			{Name: "scale", Kind: "range", Min: 0.1, Max: 4, Step: 0.1, Def: "1", Types: []string{"avatar"}, Vals: "0.1 to 4", Doc: "Zoom the figure inside the image."},
			{Name: "x", Kind: "num", Min: -2048, Max: 2048, Types: []string{"avatar"}, Vals: "-2048 to 2048", Doc: "Move the figure horizontally, in pixels."},
			{Name: "y", Kind: "num", Min: -2048, Max: 2048, Types: []string{"avatar"}, Vals: "-2048 to 2048", Doc: "Move the figure vertically, in pixels."},
			{Name: "model", Kind: "sel", Opts: []string{"slim", "classic"}, Types: []string{"avatar"}, Vals: "slim, classic", Doc: "Override the detected arm model."},
			{Name: "view", Kind: "sel", Opts: []string{"front", "back"}, Types: []string{"avatar"}, Vals: "front, back", Doc: "Which side to show (back uses different skin pixels; mirror flips horizontally)."},
			{Name: "mirror", Kind: "sel", Opts: []string{"left", "right"}, Types: []string{"avatar"}, Vals: "left, right", Doc: "Mirror the figure (flips horizontally)."},
		},
	}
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

func (body) Metadata() skintype.RendererMeta {
	return skintype.RendererMeta{
		Name:        "body",
		Label:       "Body",
		DefaultSize: 100,
		Desc:        "Full body, front or back.",
		Params: []skintype.ParamMeta{
			{Name: "size", Kind: "num", Min: 8, Max: 512, Types: []string{"body"}, Vals: "8 to 512", Doc: "Output size in pixels (also accepted as a path segment)."},
			{Name: "scale", Kind: "range", Min: 0.1, Max: 4, Step: 0.1, Def: "1", Types: []string{"body"}, Vals: "0.1 to 4", Doc: "Zoom the figure inside the image."},
			{Name: "x", Kind: "num", Min: -2048, Max: 2048, Types: []string{"body"}, Vals: "-2048 to 2048", Doc: "Move the figure horizontally, in pixels."},
			{Name: "y", Kind: "num", Min: -2048, Max: 2048, Types: []string{"body"}, Vals: "-2048 to 2048", Doc: "Move the figure vertically, in pixels."},
			{Name: "model", Kind: "sel", Opts: []string{"slim", "classic"}, Types: []string{"body"}, Vals: "slim, classic", Doc: "Override the detected arm model."},
			{Name: "view", Kind: "sel", Opts: []string{"front", "back"}, Types: []string{"body"}, Vals: "front, back", Doc: "Which side to show."},
			{Name: "mirror", Kind: "sel", Opts: []string{"left", "right"}, Types: []string{"body"}, Vals: "left, right", Doc: "Mirror the figure."},
			{Name: "layers", Kind: "layers", Types: []string{"body"}, Vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", Doc: "Set to 0 to hide that skin layer."},
		},
	}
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

func (bust) Metadata() skintype.RendererMeta {
	return skintype.RendererMeta{
		Name:        "bust",
		Label:       "Bust",
		DefaultSize: 100,
		Desc:        "Head and shoulders, second layer included.",
		Params: []skintype.ParamMeta{
			{Name: "size", Kind: "num", Min: 8, Max: 512, Types: []string{"bust"}, Vals: "8 to 512", Doc: "Output size in pixels (also accepted as a path segment)."},
			{Name: "scale", Kind: "range", Min: 0.1, Max: 4, Step: 0.1, Def: "1", Types: []string{"bust"}, Vals: "0.1 to 4", Doc: "Zoom the figure inside the image."},
			{Name: "x", Kind: "num", Min: -2048, Max: 2048, Types: []string{"bust"}, Vals: "-2048 to 2048", Doc: "Move the figure horizontally, in pixels."},
			{Name: "y", Kind: "num", Min: -2048, Max: 2048, Types: []string{"bust"}, Vals: "-2048 to 2048", Doc: "Move the figure vertically, in pixels."},
			{Name: "model", Kind: "sel", Opts: []string{"slim", "classic"}, Types: []string{"bust"}, Vals: "slim, classic", Doc: "Override the detected arm model."},
			{Name: "view", Kind: "sel", Opts: []string{"front", "back"}, Types: []string{"bust"}, Vals: "front, back", Doc: "Which side to show."},
			{Name: "mirror", Kind: "sel", Opts: []string{"left", "right"}, Types: []string{"bust"}, Vals: "left, right", Doc: "Mirror the figure."},
			{Name: "layers", Kind: "layers", Types: []string{"bust"}, Vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", Doc: "Set to 0 to hide that skin layer."},
		},
	}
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
		hatFront := !s.HatFullyOpaqueAt(40) && o.Hat
		hatBack := !s.HatFullyOpaqueAt(56) && o.Hat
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

			if hatFront {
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

			if hatBack {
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

func (pfp) Metadata() skintype.RendererMeta {
	return skintype.RendererMeta{
		Name:        "pfp",
		Label:       "Profile picture",
		DefaultSize: 128,
		Desc:        "Styled profile picture.",
		Params: []skintype.ParamMeta{
			{Name: "size", Kind: "num", Min: 8, Max: 512, Types: []string{"pfp"}, Vals: "8 to 512", Doc: "Output size in pixels (also accepted as a path segment)."},
			{Name: "scale", Kind: "range", Min: 0.1, Max: 4, Step: 0.1, Def: "1", Types: []string{"pfp"}, Vals: "0.1 to 4", Doc: "Zoom the figure inside the image."},
			{Name: "x", Kind: "num", Min: -2048, Max: 2048, Types: []string{"pfp"}, Vals: "-2048 to 2048", Doc: "Move the figure horizontally, in pixels."},
			{Name: "y", Kind: "num", Min: -2048, Max: 2048, Types: []string{"pfp"}, Vals: "-2048 to 2048", Doc: "Move the figure vertically, in pixels."},
			{Name: "model", Kind: "sel", Opts: []string{"slim", "classic"}, Types: []string{"pfp"}, Vals: "slim, classic", Doc: "Override the detected arm model."},
			{Name: "view", Kind: "sel", Opts: []string{"front", "back"}, Types: []string{"pfp"}, Vals: "front, back", Doc: "Which side to show."},
			{Name: "mirror", Kind: "sel", Opts: []string{"left", "right"}, Types: []string{"pfp"}, Vals: "left, right", Doc: "Mirror the figure."},
			{Name: "layers", Kind: "layers", Types: []string{"pfp"}, Vals: "hat, jacket, sleeves, pants, lsleeve, rsleeve, lpants, rpants", Doc: "Set to 0 to hide that skin layer."},
		},
	}
}
