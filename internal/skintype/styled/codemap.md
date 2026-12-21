# internal/skintype/styled/

## Responsibility

Flat pixel-art styled renderers: `mini` (chibi figure) and `drops` (figure with drop shadow, mc-tools.net algorithm).

## Design

- Shared `skintype.ComposeBody(s, slim, back, layers)` (`internal/skintype/body.go`) builds a 16×32 front/back figure at HD factor `s.K` with legacy 64×32 limb mirroring and layer toggles.
- `prepare(p)` parses `ViewMirror` + `Layers`; returns `back`, `mirrorLeft`, layers.
- `mini` (default 128): takes the 16×32 composition, downsamples head to 8×8 and body parts to half size via `imgutil.Box`, composes a `10*k × 20*k` chibi canvas, squares/scales with `imgutil.Square`, optional `FlipH` when `mirror=left`.
- `drops` (default 128): port of mc-tools.net avatar maker. Parameter `outline` (default true; `off/0` disables darkened edges). Draws onto a `28*k × 32*k` grid using 2D cell fills from skin atlas regions with shading factors, second layers (hat/jacket/sleeves/pants), edge darkening (`0.7`), HD body half-resolution (`halfRes` averages 2k×2k blocks below row 16k), per-pixel sampling into `size×size` with `dropsFigure=0.88` fit; mirror logic is inverted (flips unless `mirror=left`).

## Flow

`api → Prepare(Params) → RenderFunc(sk, slim, size) → *image.NRGBA`.

## Integration

- Depends on `internal/skin` (`Skin`, `K`, `Legacy`, `HatFullyOpaque`), `internal/imgutil` (`New`, `Crop`, `Over`, `FlipH`, `Box`, `Square`), `internal/skintype`.
- Registered via `skintype/all`; site `script.js` lists them under `BODYLIKE`/`AAABLE` (their `Layers` parse accepts `aa`, but these pixel renderers do not use it).
- Tests: `hd_test.go`.
