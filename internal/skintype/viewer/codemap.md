# internal/skintype/viewer/

## Responsibility

Interactive 3D viewer page served at `/3d/{player}` (`package viewer`, `viewer.go`).

## Design

- Registers `page{}` as a `skintype.Page` named `"3d"` with `NeedsSkin() = false` (so no provider lookup happens just to return HTML) and `Serve` writing embedded HTML (`Cache-Control: public, max-age=300`, `Content-Type: text/html; charset=utf-8`).
- HTML uses the vendored `skinview3d.bundle.js` served by `internal/site` (always available even with `DISABLE_SITE=true`).
- Inline script derives the player from `location.pathname` (never inserted by the server), fetches `/skin/{player}` (+ optional `?priority=`), reads `X-Skin-Model` for slim vs default, loads cape from `/cape/{player}` unless `?cape=false` or `?cape=0`.
- Query params: `animation` (walk/run/idle/wave/fly/crouch/none), `rotate=false`, `bg=transparent|RRGGBB`, `cape=false` or `cape=0`, layer toggles `hat/jacket/sleeves/pants/lsleeve/rsleeve/lpants/rpants` (`0`/`false` hides) or `layers=0`, `priority`.
- Sets favicon to `/avatar/{player}?size=64`, status messages for JS/WebGL/skin failures, window resize handling.

## Flow

`GET /3d/{player} → api.dispatch → skintype.Get("3d") → servePage (NeedsSkin false → p.Serve) → HTML → browser fetches /skinview3d.bundle.js, /skin/{player}, /cape/{player}`.

## Integration

- Depends on `internal/skin`, `internal/skintype`; serves reference to `site` bundle route (`internal/api/api.go`).
- Registered via `skintype/all`; documented in README and `site/static/script.js` (`V3D`).
