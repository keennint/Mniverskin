# internal/skintype/

## Responsibility

Pluggable skin-type contract and registry: image renderers (served at `/{type}/{player}[/{size}][.png]`) and non-image pages (`skin`, `download`, `3d`), plus shared query-parameter parsing.

## Design

- `RenderFunc func(s *skin.Skin, slim bool, size int) *image.NRGBA`.
- `Renderer` interface: `Name() string`, `DefaultSize() int`, `Prepare(Params) (RenderFunc, error)`. `Prepare` validates query params before any provider lookup; errors (type `Error`) become HTTP 400.
- `Smooth` optional interface (`Smooth() bool`): 3D renderers; API re-renders bigger when zooming (`scale > 1`, up to 2048) and uses a minimum 64px canvas.
- `CapeAware` optional interface: `PrepareCape(Params, cape *image.NRGBA) (RenderFunc, error)`; renderers that can draw the player's cape. `cape` is nil when the player has none or the request set `cape=0`; the render must then be identical to `Prepare`'s. `api.serveImage` looks the cape up (`Server.capeForRender`, service-cached) only on cache misses and only for `CapeAware` renderers.
- `Page` interface: `Name() string`, `NeedsSkin() bool`, `Serve(w, r, player, *skin.Skin)`. Pages write their own response (raw PNG, viewer HTML).
- Registry (`Register`, `Get`, `Names`): mutex-guarded map; `Register` panics if value is neither Renderer nor Page; `Names()` sorted.
- `Params{Q url.Values}` validating accessors:
  - `Get`, `Flag(name, def)` (accepts `0/false/off/no/none` as false; empty → default; `on/true/yes` etc. true), `ParseFlag`.
  - `Angle(name, min, max)` → `*float64` or `Error`.
  - `ViewMirror()` → `back`, `mirrorLeft` from `?view=front|back` and `?mirror=left|right`.
  - `Layers()` → `Layers{Hat, Jacket, LeftSleeve, RightSleeve, LeftPants, RightPants, AA}` from `hat`, `jacket`, `sleeves`, `pants`, `lsleeve`, `rsleeve`, `lpants`, `rpants` (sleeves/pants act as group defaults) and `aa`/`antialias` (`off|1-4`, default 3).
- `ComposeBody(s, slim, back, o)` (`body.go`): shared 16k×32k body composition (front/back, slim/classic arms, layer toggles, legacy mirrors, HD scaling, opaque-hat skip) used by `flat` and `styled` renderers.

## Flow

`api.dispatch` resolves path type via `skintype.Get`; `api.serve` routes to `serveImage` (calls `rd.Prepare`, then `renderPNG`) or `servePage`. `api.trace/timeRenders` iterates `Names()` and `Get`. `skintype/all` blank-imports all implementation packages.

## Integration

- Depends on `internal/skin`.
- Consumers: `internal/api` (`api.go`, `trace.go`), `cmd/skinapi/main.go` (blank import `all`), `internal/site/static/script.js` (type/parameter metadata mirrors this API).
- Subpackages (each has its own `codemap.md`): `all`, `flat`, `iso`, `raw`, `styled`, `viewer`.
- Adding a type: implement `Renderer` or `Page`, call `skintype.Register` in `init()`, add blank import to `all/all.go`.
