package bench

import (
	"bytes"
	"fmt"
	"image/png"
	"net/url"
	"skinapi/internal/imgutil"
	"testing"

	"skinapi/internal/assets"
	"skinapi/internal/skin"
	"skinapi/internal/skintype"
	_ "skinapi/internal/skintype/all"
)

func BenchmarkRender(b *testing.B) {
	sk, _ := skin.Decode(assets.Steve, false)
	for _, name := range skintype.Names() {
		t, _ := skintype.Get(name)
		rd, ok := t.(skintype.Renderer)
		if !ok {
			continue
		}
		f, err := rd.Prepare(skintype.Params{Q: url.Values{}})
		if err != nil {
			continue
		}
		for _, size := range []int{64, 256, 512} {
			b.Run(fmt.Sprintf("%s/%d", name, size), func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					f(sk, false, size)
				}
			})
		}
	}
}

func BenchmarkEncodeStdlib(b *testing.B) {
	sk, _ := skin.Decode(assets.Steve, false)
	t, _ := skintype.Get("isobody")
	f, _ := t.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
	img := f(sk, false, 512)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		png.Encode(&buf, img)
	}
}

func BenchmarkEncodeStdlibFast(b *testing.B) {
	sk, _ := skin.Decode(assets.Steve, false)
	t, _ := skintype.Get("isobody")
	f, _ := t.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
	img := f(sk, false, 512)
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		enc.Encode(&buf, img)
	}
}

// BenchmarkEncodePNG benchmarks the production encoder (imgutil.EncodePNG).
func BenchmarkEncodePNG(b *testing.B) {
	sk, _ := skin.Decode(assets.Steve, false)
	t, _ := skintype.Get("isobody")
	f, _ := t.(skintype.Renderer).Prepare(skintype.Params{Q: url.Values{}})
	img := f(sk, false, 512)
	var n int
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		imgutil.EncodePNG(&buf, img)
		n = buf.Len()
	}
	b.ReportMetric(float64(n), "bytes")
}
