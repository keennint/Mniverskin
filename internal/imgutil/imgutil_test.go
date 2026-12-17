package imgutil

import (
	"bytes"
	"image"
	"math/rand"
	"testing"
)

func randImg(w, h int) *image.NRGBA {
	img := New(w, h)
	rand.New(rand.NewSource(7)).Read(img.Pix)
	return img
}

func TestCropMatchesPixelCopy(t *testing.T) {
	src := randImg(64, 64)
	for _, c := range [][4]int{{0, 0, 8, 8}, {8, 8, 8, 8}, {-4, -4, 16, 16}, {60, 60, 10, 10}, {70, 0, 4, 4}, {0, 0, 64, 64}} {
		want := New(c[2], c[3])
		for yy := 0; yy < c[3]; yy++ {
			for xx := 0; xx < c[2]; xx++ {
				want.SetNRGBA(xx, yy, src.NRGBAAt(c[0]+xx, c[1]+yy))
			}
		}
		if got := Crop(src, c[0], c[1], c[2], c[3]); !bytes.Equal(got.Pix, want.Pix) {
			t.Errorf("Crop%v differs", c)
		}
	}
}

func TestFlipAndNearestMatchPixelCopy(t *testing.T) {
	src := randImg(37, 21)
	flip := New(37, 21)
	for y := 0; y < 21; y++ {
		for x := 0; x < 37; x++ {
			flip.SetNRGBA(36-x, y, src.NRGBAAt(x, y))
		}
	}
	if !bytes.Equal(FlipH(src).Pix, flip.Pix) {
		t.Error("FlipH differs")
	}
	for _, d := range [][2]int{{74, 42}, {10, 10}, {100, 3}, {1, 1}} {
		want := New(d[0], d[1])
		for y := 0; y < d[1]; y++ {
			for x := 0; x < d[0]; x++ {
				want.SetNRGBA(x, y, src.NRGBAAt((2*x+1)*37/(2*d[0]), (2*y+1)*21/(2*d[1])))
			}
		}
		if !bytes.Equal(Nearest(src, d[0], d[1]).Pix, want.Pix) {
			t.Errorf("Nearest%v differs", d)
		}
	}
}
