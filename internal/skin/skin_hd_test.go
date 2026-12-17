package skin

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func mkPNG(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x % 256), G: uint8(y % 256), B: 50, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func TestDecodeTLauncherHD(t *testing.T) {
	s, err := Decode(mkPNG(1024, 512), false)
	if err != nil {
		t.Fatal(err)
	}
	if s.K != 16 || !s.Legacy() {
		t.Fatalf("K=%d legacy=%v", s.K, s.Legacy())
	}
}

func TestDecodeDimensions(t *testing.T) {
	cases := []struct {
		name    string
		w, h    int
		wantErr bool
		wantK   int
		legacy  bool
	}{
		{"64x32", 64, 32, false, 1, true},
		{"64x64", 64, 64, false, 1, false},
		{"128x128", 128, 128, false, 2, false},
		{"256x256", 256, 256, false, 4, false},
		{"512x512", 512, 512, false, 8, false},
		{"1024x1024", 1024, 1024, false, 16, false},
		{"256x128", 256, 128, false, 4, true},
		{"1024x512", 1024, 512, false, 16, true},
		{"192x192", 192, 192, false, 3, false},
		{"128x96", 128, 96, true, 0, false},
		{"100x100", 100, 100, true, 0, false},
		{"64x48", 64, 48, true, 0, false},
		{"128x32", 128, 32, true, 0, false},
		{"65x64", 65, 64, true, 0, false},
		{"80x80", 80, 80, true, 0, false},
		{"64x1024", 64, 1024, true, 0, false},
		{"1024x64", 1024, 64, true, 0, false},
	}
	for _, c := range cases {
		s, err := Decode(mkPNG(c.w, c.h), false)
		if c.wantErr {
			if err == nil {
				t.Errorf("%s: expected error", c.name)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: unexpected err: %v", c.name, err)
			continue
		}
		if s.K != c.wantK {
			t.Errorf("%s: K=%d want %d", c.name, s.K, c.wantK)
		}
		if s.Legacy() != c.legacy {
			t.Errorf("%s: legacy=%v want %v", c.name, s.Legacy(), c.legacy)
		}
	}
}
