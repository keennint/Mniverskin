package imgutil

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"io"
	"sync"

	"github.com/klauspost/compress/zlib"
)

// EncodePNG writes img as an 8-bit RGBA PNG. It is several times faster than image/png:
// rows are filtered with Sub and compressed with klauspost's fast deflate, and the
// compressor and scratch buffers are pooled. The output decodes to the same pixels.
func EncodePNG(w io.Writer, img *image.NRGBA) error {
	b := img.Bounds()
	width, height := b.Dx(), b.Dy()
	e := encPool.Get().(*encoder)
	defer encPool.Put(e)

	e.z.Reset(nil)
	e.out.Reset()
	e.z.Reset(&e.out)
	rowLen := width * 4
	if cap(e.row) < rowLen+1 {
		e.row = make([]byte, rowLen+1)
	}
	row := e.row[:rowLen+1]
	row[0] = 1 // filter type Sub
	for y := 0; y < height; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+rowLen]
		copy(row[1:5], src[:4])
		for i := 4; i < rowLen; i++ {
			row[1+i] = src[i] - src[i-4]
		}
		if _, err := e.z.Write(row); err != nil {
			return err
		}
	}
	if err := e.z.Close(); err != nil {
		return err
	}

	if _, err := io.WriteString(w, "\x89PNG\r\n\x1a\n"); err != nil {
		return err
	}
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:], uint32(width))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(height))
	ihdr[8], ihdr[9] = 8, 6 // 8 bits, RGBA
	if err := chunk(w, "IHDR", ihdr[:]); err != nil {
		return err
	}
	if err := chunk(w, "IDAT", e.out.Bytes()); err != nil {
		return err
	}
	return chunk(w, "IEND", nil)
}

type encoder struct {
	z   *zlib.Writer
	out bytes.Buffer
	row []byte
}

var encPool = sync.Pool{New: func() any {
	z, _ := zlib.NewWriterLevel(io.Discard, zlib.BestSpeed)
	return &encoder{z: z}
}}

func chunk(w io.Writer, kind string, data []byte) error {
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(data)))
	copy(hdr[4:], kind)
	crc := crc32.NewIEEE()
	crc.Write(hdr[4:])
	crc.Write(data)
	var tail [4]byte
	binary.BigEndian.PutUint32(tail[:], crc.Sum32())
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	_, err := w.Write(tail[:])
	return err
}
