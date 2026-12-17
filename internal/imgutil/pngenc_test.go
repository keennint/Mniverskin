package imgutil

import (
	"bytes"
	"image"
	"image/png"
	"math/rand"
	"testing"
)

func TestEncodePNGRoundTrip(t *testing.T) {
	for _, dim := range [][2]int{{1, 1}, {3, 5}, {64, 64}, {257, 130}} {
		img := image.NewNRGBA(image.Rect(0, 0, dim[0], dim[1]))
		rand.New(rand.NewSource(1)).Read(img.Pix)
		var buf bytes.Buffer
		if err := EncodePNG(&buf, img); err != nil {
			t.Fatal(err)
		}
		got, err := png.Decode(&buf)
		if err != nil {
			t.Fatalf("%v: %v", dim, err)
		}
		n, ok := got.(*image.NRGBA)
		if !ok || !bytes.Equal(n.Pix, img.Pix) {
			t.Fatalf("%v: pixels differ after round trip", dim)
		}
	}
}
