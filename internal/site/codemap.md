# internal/site/

## Responsibility

Serves the embedded documentation/playground website and the vendored 3D viewer bundle. (`package site`, `site.go`.)

## Design

- `//go:embed static` into `embed.FS`; at `init()` every file declared in `types` is read, gzip-compressed at `BestCompression`, and given a short SHA-256 ETag.
- `Serve(w, r, name)` writes an asset with `Content-Type`, `Cache-Control: public, max-age=300`, `Vary: Accept-Encoding`, `ETag`, optional gzip, `Content-Length`, 304 on `If-None-Match`, HEAD-safe.
- `ServeIndex` replaces `{{ORIGIN}}` placeholders with the request origin (honours `X-Forwarded-Proto` / TLS, validates host with `originRe`), recomputes ETag, and sets a strict CSP (`default-src 'self'; script-src 'self'; style-src 'self'; img-src * data: blob:; connect-src *; frame-src *; object-src 'none'; base-uri 'none'; form-action 'none'`).
- `WantsHTML(r)` checks `Accept: text/html` so `/` can serve either HTML docs or JSON index.
- `skinview3d.bundle.js` is always served (needed by `/3d/{player}` even when `DISABLE_SITE=true`).

## Flow

`api.New` registers routes calling `site.ServeIndex` (`/`) and `site.Serve` (`/styles.css`, `/script.js`, `/favicon.svg`, `/favicon.ico`, `/skinview3d.bundle.js`). Static assets are duplicated nowhere else.

## Integration

- Consumers: `internal/api/api.go` (`New`), `internal/skintype/viewer` (loads `/skinview3d.bundle.js` in its HTML).
- Content owned by `internal/site/static/` (see its `codemap.md`); editing rules (no build step, CSP, single-source API metadata) are in `internal/site/README.md`.
