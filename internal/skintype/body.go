package skintype

import (
	"image"

	"skinapi/internal/imgutil"
	"skinapi/internal/skin"
)

// ComposeBody draws the 16k x 32k front or back figure: base body plus the
// second-layer parts enabled in o, mirroring limbs on legacy 64x32 textures.
func ComposeBody(s *skin.Skin, slim, back bool, o Layers) *image.NRGBA {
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
		if o.Hat && !s.HatFullyOpaqueAt(40) {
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
	if o.Hat && !s.HatFullyOpaqueAt(56) {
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
