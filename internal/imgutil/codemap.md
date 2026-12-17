# internal/imgutil/

## Responsibility

Small NRGBA image helpers shared by renderers, plus a fast PNG encoder (`imgutil.go`, `pngenc.go`).

## Design

- Primitives (`imgutil.go`):
  - `New(w,h)` → transparent `*image.NRGBA`.
  - `Crop(src, x,y,w,h)` copies a region, transparent outside source.
  - `Over(dst, src, x,y)` alpha-composites `src` onto `dst`.
  - `FlipH(src)` horizontal mirror.
  - `Nearest(src, w,h)` nearest-neighbour scaling (pixel-art crisp).
  - `Box(src, w,h)` alpha-weighted box downsample.
  - `Reframe(src, cw,ch, scale, dx,dy, smooth)`: scales around canvas center, offsets, crops overflow; smooth uses `golang.org/x/image/draw.CatmullRom`, else `Nearest`.
  - `Square(art, size)`: centers art on transparent square canvas and nearest-scales to size.
- Encoder (`pngenc.go`): `EncodePNG(w, img)` writes 8-bit RGBA PNG manually — Sub row filter, `klauspost/compress/zlib` BestSpeed, pooled encoder/scratch buffers, IHDR/IDAT/IEND chunks with CRC32. Several times faster than `image/png`, same decoded pixels.

## Flow

Called from `flat`, `styled`, `api` (`renderPNG` reframe/encode, `extra.go` capefront crop/Nearest/EncodePNG), and `service` tests use decode helpers. `iso` does not use these (own rasterizer).

## Integration

- Depends on `golang.org/x/image/draw` and `github.com/klauspost/compress/zlib`.
- Consumers: `internal/skintype/flat`, `internal/skintype/styled`, `internal/api`.
- Tests: `imgutil_test.go`, `pngenc_test.go`.
