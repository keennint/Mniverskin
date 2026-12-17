# internal/skin/

## Responsibility

Core skin value model and PNG texture validation/decoding shared by providers, service and renderers (`package skin`, `skin.go`).

## Design

- Sentinel errors: `ErrNotFound`, `ErrUnavailable`, `ErrTooLarge`.
- Limits: `MaxBytes` (1MiB capes), `MaxTextureBytes` (4MiB), `MaxDimension` (1024), `MinWidth` 64, `MinHeight` 32.
- `Skin{PNG []byte, Image *image.NRGBA, Slim bool, Source string, K int}` plus lazy `base` via `sync.Once`. `K = width/64` is the HD factor.
- `Decode(b, slim)`: size cap → `png.DecodeConfig` → dimensions 64..1024, width multiple of 64, height equal to width (64x64-style with unused lower area) or half width (legacy 64x32) → `png.Decode` into NRGBA (converted if needed). Returns `*Skin`.
- `Base()`: for HD (`K>1`) creates a 64-grid skin by sampling the center pixel of each K×K block; `K==1` returns self. Used by pixel-art logic (`LooksSlim`, `HatFullyOpaque`).
- `Legacy()`: true when height*2 ≤ width (old 64×32 layout).
- `LooksSlim()`: infers slim model from transparent arm columns at (54,20,2,12) and (46,52,2,12).
- `HatFullyOpaque()`: detects legacy artifact where the hat face region (40..48, 8..16) is fully opaque.
- `ParseModel(m)`: `slim|alex` → true, `classic|default|steve` → false, else nil (auto).
- `ValidCape(b)`: PNG between 22×17 and 1024×1024, ≤1MiB.

## Flow

`provider.httpx.Texture/Cape` → `skin.Decode`/`ValidCape` → `service` caches `*Skin` (memory/disk) → `api.renderPNG` applies model precedence → renderers consume `Image`, `K`, helpers; `api` / `service` return `PNG`.

## Integration

- Consumers: all providers (`httpx`), `internal/service`, `internal/api`, all `internal/skintype` packages.
- Disk persistence in `service/disk.go` stores raw PNG + slim/source flags and re-decodes on load.
- Tests: `skin_hd_test.go`.
