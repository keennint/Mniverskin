package iso

import (
	"bytes"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
	"skinapi/internal/skintype/testutil"
)

func TestHDMatchesVanilla(t *testing.T) {
	s, _ := skin.Decode(assets.Steve, false)
	const k = 4
	h := testutil.HD(t, s, k)
	if h.K != k {
		t.Fatalf("decode: K=%d", h.K)
	}
	o := skintype.Layers{Hat: true, Jacket: true, LeftSleeve: true, RightSleeve: true, LeftPants: true, RightPants: true, AA: 1}
	for _, m := range []mode{head, isoBust, isoBody, bigHead} {
		a := render(s, 128, false, 30, 20, m, o, nil)
		c := render(h, 128, false, 30, 20, m, o, nil)
		if !bytes.Equal(a.Pix, c.Pix) {
			t.Errorf("mode %v: HD differs", m)
		}
	}
}
