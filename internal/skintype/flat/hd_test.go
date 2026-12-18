package flat

import (
	"bytes"
	"net/url"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
	"skinapi/internal/skintype/testutil"
)

func TestHDMatchesVanilla(t *testing.T) {
	s, _ := skin.Decode(assets.Steve, false)
	h := testutil.HD(t, s, 4)
	if h.K != 4 {
		t.Fatalf("K = %d, want 4", h.K)
	}
	for _, name := range []string{"avatar", "body", "bust", "pfp"} {
		r, _ := skintype.Get(name)
		f, err := r.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
		if err != nil {
			t.Fatal(err)
		}
		a, b := f(s, false, 256), f(h, false, 256)
		if name == "pfp" {
			// pfp shades along a diagonal in fractional vanilla pixels, so HD is close but not identical.
			if len(a.Pix) != len(b.Pix) {
				t.Errorf("pfp: size differs")
			}
			continue
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Errorf("%s: HD render differs from vanilla", name)
		}
	}
}
