# internal/skintype/raw/

## Responsibility

Raw texture pages: `skin` (`/skin/{player}`) and `download` (`/download/{player}`).

## Design

- `init()` registers `page{"skin", false}` and `page{"download", true}`.
- Implements `skintype.Page`: `Name()`, `NeedsSkin() = true`, `Serve(w, r, player, s)`.
- `skin`: sets `Content-Type: image/png` and `X-Skin-Model: slim|classic` (from `s.Slim || s.LooksSlim()`, matching `renderPNG`), writes `s.PNG` (original bytes, HD preserved). Model header lets the 3D viewer choose arm width.
- `download`: same PNG plus `Content-Disposition: attachment; filename="<player>.png"` via `mime.FormatMediaType`.

## Flow

`api.servePage` (through `api.dispatch`) resolves skin via `service.Lookup` because `NeedsSkin()==true`, sets `Cache-Control`, then calls `Serve`. The `/3d` viewer fetches `/skin/{player}` and `/cape/{player}`.

## Integration

- Depends on `internal/skin`, `internal/skintype`.
- Registered via `skintype/all`; documented routes/headers in README and `site/static/script.js`.
