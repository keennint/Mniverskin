# internal/skintype/flat/

## Responsibility

2D pixel-art renderers: `avatar`, `bust`, `body`, `pfp`.

## Design

- Shared helpers: `part(s, x,y,w,h, hx,hy)` crops a region at HD scale `s.K` and composites its overlay layer (hat/jacket/sleeve/pants) if in bounds; `on(enabled, x)` moves disabled overlay coordinates out of range; `hatX` skips the hat overlay when `s.HatFullyOpaque()` detects an opaque legacy hat artifact.
- `avatar` (default 64): 8×8 face at (8,8) + hat at (40,8), `Nearest` scaled to size. Ignores `slim`; no params.
- `body` (default 100): `Prepare` reads `ViewMirror` + `Layers`; `skintype.ComposeBody` composes a 16×32 figure (front or back, classic/slim arm widths, legacy 64×32 handling flipping right limbs, per-layer toggles) then `imgutil.Nearest` to `size/2 × size`; optional `FlipH` for mirror.
- `bust` (default 100): builds body at width 160, crops top half, scales to size; same params as body.
- `pfp` (default 128): stylized 20×20 pixel-art bust (ported from tinybrickboy/mcskin-api), front/back layouts with hat/overlay handling, diagonal darkening shading per pixel, `Nearest` scale, mirror flip.
- All renderers handle HD via `s.K` (crops multiply coordinates by K).

## Flow

`api` calls `Prepare(Params)` → returns `RenderFunc`; `api.renderPNG` resolves slim model and passes skin/size; renderer returns `*image.NRGBA`.

## Integration

- Depends on `internal/skin` (`Skin`, `K`, `Legacy`, `HatFullyOpaque`), `internal/imgutil` (`Crop`, `Over`, `Nearest`, `FlipH`, `New`), `internal/skintype` (`Params`, `Layers`, `ViewMirror`, `Register`).
- Registered via `skintype/all`; mirrored in `internal/site/static/script.js` `TYPES`/`PARAMS`.
- Tests: `hd_test.go`.
