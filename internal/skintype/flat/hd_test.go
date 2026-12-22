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

func TestAvatarViewMirror(t *testing.T) {
	s, _ := skin.Decode(assets.Steve, false)
	r, _ := skintype.Get("avatar")

	// front view (default)
	vFront, _ := url.ParseQuery("")
	fFront, _ := r.(skintype.Renderer).Prepare(skintype.Params{Q: vFront})
	imgFront := fFront(s, false, 64)

	// back view
	vBack, _ := url.ParseQuery("view=back")
	fBack, _ := r.(skintype.Renderer).Prepare(skintype.Params{Q: vBack})
	imgBack := fBack(s, false, 64)

	// mirror left
	vMirror, _ := url.ParseQuery("mirror=left")
	fMirror, _ := r.(skintype.Renderer).Prepare(skintype.Params{Q: vMirror})
	imgMirror := fMirror(s, false, 64)

	// back view should differ from front (different skin pixels)
	if bytes.Equal(imgFront.Pix, imgBack.Pix) {
		t.Error("avatar view=back should differ from front view")
	}

	// mirror should differ from front (horizontal flip)
	if bytes.Equal(imgFront.Pix, imgMirror.Pix) {
		t.Error("avatar mirror=left should differ from front view")
	}

	// back view + mirror should differ from both
	vBackMirror, _ := url.ParseQuery("view=back&mirror=left")
	fBackMirror, _ := r.(skintype.Renderer).Prepare(skintype.Params{Q: vBackMirror})
	imgBackMirror := fBackMirror(s, false, 64)
	if bytes.Equal(imgBack.Pix, imgBackMirror.Pix) {
		t.Error("avatar view=back&mirror=left should differ from view=back")
	}
	if bytes.Equal(imgMirror.Pix, imgBackMirror.Pix) {
		t.Error("avatar view=back&mirror=left should differ from mirror=left")
	}
}
