package bench

import (
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
)

// TestRenderHashes writes a digest of every render to $RENDER_HASH_OUT so two builds can be compared.
func TestRenderHashes(t *testing.T) {
	out := os.Getenv("RENDER_HASH_OUT")
	if out == "" {
		t.Skip("RENDER_HASH_OUT not set")
	}
	sk, _ := skin.Decode(assets.Steve, false)
	var s string
	for _, name := range []string{"isohead", "isobust", "isobody", "3dpfp", "drops"} {
		k, _ := skintype.Get(name)
		for _, size := range []int{64, 256, 512, 700} {
			f, err := k.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
			if err != nil {
				t.Fatal(err)
			}
			img := f(sk, false, size)
			s += fmt.Sprintf("%s/%d %x\n", name, size, sha256.Sum256(img.Pix))
		}
	}
	os.WriteFile(out, []byte(s), 0o644)
}
