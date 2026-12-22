# internal/api/

## Responsibility

HTTP layer: routing, request validation, per-player URL exceptions, skin-type dispatch, render scheduling/coalescing, ETag/Cache-Control responses, rate limiting, access logging, provider status, Prometheus metrics, live trace endpoint, and serving the embedded site.

## Design

- `Server` holds `config.Config`, `*service.Service`, a 64MB in-memory render cache (`cache.Cache[rendered]`, keys from `renderKey(r)`: lowercased path plus `r.URL.Query().Encode()` with query case preserved), and a `scheduler`.
- Middleware chain from `New`: `headers(accessLog(limit(mux)))`.
  - `headers`: CORS `*`, exposes `X-Skin-Model, ETag, Retry-After`, `nosniff`, referrer policy.
  - `limit`: per-IP fixed-window limiter; a deployment-wide ceiling (`GLOBAL_RATE_LIMIT_PER_MINUTE`) runs first under the same single key; `unlimited` paths (`/`, `/health`, static assets, `/providers`, `/metrics`, `/timings`) bypass both; 429 + `Retry-After: 60`. `clientIP` uses rightmost `X-Forwarded-For` when `TRUST_PROXY`, else `RemoteAddr` host.
  - `accessLog`: structured slog line per non-quiet request.
- Routes (`api.go`): `GET /skinview3d.bundle.js` always; when site enabled: `/`, `/styles.css`, `/script.js`, `/favicon.svg`, `/favicon.ico`, `/trace/{player}`, `/timings`; always: `/health`, `/providers`, `/metrics`, `GET /{a}/{b}`, `GET /{a}/{b}/{c}`. `/` serves HTML docs when `site.WantsHTML(r)`, otherwise (and always when `DISABLE_SITE=true`) `index()` returns JSON `{name, types, providers, usage}` built from `skintype.Names()` and `provider.All()`; `DISABLE_SITE` also removes `/trace` and `/timings`.
- `dispatch`: `/cape/{player}` and `/capefront/{player}[/{size}]` special-cased; if path segment names a registered `skintype`, applies `@player.param` exceptions, supports `@name.type=...` rewriting path/query to the new type, then `serve`; `/{player}/{size}` falls back to `avatar`.
- `serve`: validates username (`usernameRe`, max 36 runes), applies `applyPlayerParams`, validates `priority` via `svc.Order`, then routes to `serveImage` (Renderer) or `servePage` (Page).
- `serveImage`: parse size (path segment `.png` or `?size=`, 8–512), `parseFrame` (`scale` 0.1–4, `x`/`y` ±2048), `rd.Prepare`; render-cache hit validated by `renderCurrent` (compares `svc.Peek` current skin PNG with cached source), lookup via `resolve`, render via `sched.run`, metrics phases (`image:lookup`, `image:queue`, `image:render:<type>`, `image:total`, `image:cache_hit`), `Server-Timing`, ETag from SHA-256[:8], cache 5min unless degraded, `Cache-Control` from `cacheControl` (300s / s-maxage 900 / SWR 600; degraded max-age 20).
- `renderPNG`: resolves slim model (`?model` > source `Slim` > `LooksSlim()`), auto-sizes smooth `Smooth` renderers when `scale > 1`, calls render func, `imgutil.Reframe`, `imgutil.EncodePNG`.
- `resolve`: `svc.Lookup`; Found returns skin; missing/unavailable returns Steve default, or 404/503 with `?default=404` (503 + `Retry-After: 20` when Unavailable).
- `extra.go`: `capeForRender` (decoded cape for iso 3D renders: nil on `cape=0`/no cape/decode failure → skin-only, plus `degraded=true` when the cape source is unavailable so `serveImage` skips the render cache and shortens `Cache-Control`; called from `serveImage` for `CapeAware` renderers on cache misses), `capeRequest`/`serveCape`/`serveCapeFront` (applies player params before size and cache key; crops 10×16 face at (1,1) on 64-wide cape grid, Nearest-scale to size, cached 5min), `providersStatus` (`GET /providers` JSON: name, priority ID, default position, cape/uuid capability, metrics snapshot), `metricsText` (`GET /metrics` delegates `metrics.Write`).
- `scheduler.go`: semaphore of `RenderConcurrency`, bounded queue `RenderMaxQueue` (overflow `errBusy` → 503 `Retry-After: 1`), inflight map coalesces identical render keys, panic recovery, context cancellation.
- `trace.go`: `GET /trace/{player}` limited to `TraceConcurrency` concurrent traces (env `TRACE_CONCURRENCY`, default 4, min 1; unset values clamped to 4 in `api.New`), 15s timeout, `no-store`, calls `svc.Trace` (cache bypass, no store; still admitted against the lookup budget so a trace flood cannot hammer the providers).
- `applyPlayerParams`: scans `@name.param=value` query keys (plus `@Name{k=v,...}` brace carriers, which are expanded and removed); drops them for all players, and for a case-insensitive player match copies value onto plain `param`. Applied before cache keys are built.

## Flow

`request → headers → accessLog → limit → mux → dispatch → applyPlayerParams → serve` → Renderer: cache check → `resolve` (`service.Lookup`) → `sched.run(render) → renderPNG` → ETag/cache → response. Page: `resolve` (if `NeedsSkin`) → `page.Serve`.

## Integration

- Depends on: `config`, `service`, `skintype`, `provider`, `skin`, `site`, `metrics`, `ratelimit`, `cache`, `imgutil`.
- Called by `cmd/skinapi/main.go` (`api.New`).
- Endpoints `/providers`, `/timings`, `/trace` feed `internal/site/static/script.js`; `/skin`, `/cape`, image and `/3d` URLs are used by the docs/playground and the 3D viewer page.
