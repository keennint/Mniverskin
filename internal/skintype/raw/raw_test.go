package raw

import (
	"bytes"
	"image"
	"image/png"
	"net/http/httptest"
	"testing"

	"skinapi/internal/skin"
)

func TestSkinModelHeaderUsesSlimDetection(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 64, 64))); err != nil {
		t.Fatal(err)
	}
	s, err := skin.Decode(buf.Bytes(), false)
	if err != nil {
		t.Fatal(err)
	}
	if s.Slim || !s.LooksSlim() {
		t.Fatalf("test skin: Slim=%v LooksSlim=%v", s.Slim, s.LooksSlim())
	}
	rec := httptest.NewRecorder()
	page{name: "skin"}.Serve(rec, httptest.NewRequest("GET", "/skin/foo", nil), "foo", s)
	if got := rec.Header().Get("X-Skin-Model"); got != "slim" {
		t.Fatalf("X-Skin-Model = %q, want slim", got)
	}
}
