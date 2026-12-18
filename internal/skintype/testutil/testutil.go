// Package testutil provides shared test helpers for skintype packages.
package testutil

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"skinapi/internal/skin"
)

// HD upscales a skin k times with nearest neighbour and returns the decoded HD skin.
// Used by skintype package HD tests to verify HD renders match vanilla.
func HD(t *testing.T, s *skin.Skin, k int) *skin.Skin {
	t.Helper()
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
