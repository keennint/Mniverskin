# Mniverskin / Skin API — Repository Atlas

## Responsibility

Self-hosted Minecraft skin rendering API in Go (`module skinapi`, Go 1.23). Resolves a player name/UUID/texture id across pluggable skin providers, caches results in memory and on disk, and renders PNG skin types (avatar, bust, body, pfp, 3D/iso, mini, drops, raw skin/cape) plus an interactive 3D viewer and an embedded docs/playground site. No external database; single static binary.

## Root Assets

| Path | Role |
|---|---|
| `README.md` | User documentation: endpoints, query parameters, env config, deployment, extension recipes. |
| `go.mod` / `go.sum` | Module `skinapi`; deps `golang.org/x/image`, `github.com/klauspost/compress`. |
| `Dockerfile` | Multi-stage build → distroless non-root image; builds `./cmd/skinapi`, sets `PORT=8080`, `CACHE_DIR=/data/cache`. |
| `docker-compose.yml` | Local run mapping env vars (`PROVIDERS`, `DRASL_URL`, `CACHE_DIR`, `EXTRA_BLESSING_SITES`, `DISABLE_SITE`, `RATE_LIMIT_PER_MINUTE`, `METRICS_TOKEN`) and `/data` volume. |
| `.github/workflows/run-task.yml` | CI worker workflow triggered by `repository_dispatch`; clones target repo, runs supplied test/bench commands, posts results. Not part of the Go build. |
| `LICENSE` | MIT. |
| `.slim/codemap.json` | Codemap change-detection state (file hashes, include/exclude patterns). Not runtime code. |

## Design

Registry + plugin architecture: the core never names a concrete provider or skin type.

- **Providers** register in `init()` (`provider.Register`) and are loaded by blank imports in `internal/provider/all`. Capabilities are discovered by interface assertions: `Provider`, `NameFilter`, `UUIDProvider`, `CapeProvider`, `TextureIDProvider`.
- **Skin types** register in `init()` (`skintype.Register`) and are loaded by `internal/skintype/all`. They implement either `Renderer` (returns an image, framed/cached/ETagged by the API layer) or `Page` (writes its own response).
- **Lookup pipeline** (`internal/service`) races providers in priority order with a per-provider stagger (fixed or adaptive from EWMA latency), singleflight coalescing, TTL cache with stale-while-revalidate, disk persistence and stale-on-disk fallback, per-provider circuit breaker, and popularity-based prewarm.
- **HTTP layer** (`internal/api`) validates routes/params, applies `@name.param` per-player URL exceptions before cache keys, caches rendered images, bounds concurrent renders via scheduler, rate limits per IP, and serves metrics/status/site.
- **Site** (`internal/site`) embeds `static/` assets; `script.js` holds the single source of truth for API types/params/routes/playground and talks to `/providers`, `/timings`, `/trace`.

## Flow

Request lifecycle for an image type:

1. `GET /{type}/{player}[/{size}]` → `api.New` middleware: `headers` → `accessLog` → `limit` (unless unlimited path) → Go 1.22 `ServeMux` → `dispatch`.
2. `dispatch` finds the `skintype` by name, applies `@player.param` exceptions (and `@name.type` swap), calls `serve`: validates username/priority, routes to `serveImage` or `servePage`.
3. `serveImage` parses size/frame/type params, checks the 64MB render cache (`renderCurrent` validates against `service.Peek`), then `resolve` → `service.Lookup`.
4. `service.Lookup` → `do`: fresh memory cache hit, stale-while-revalidate background refresh, or singleflight `run` → `query` → `race` → provider `Fetch*` (or `FetchUUID`/`FetchTextureID`) → `skin.Skin`.
5. `run` persists results to disk (`diskcache`), applies TTLs/degraded stale fallback, stores in memory `cache`.
6. Back in API: `scheduler.run` coalesces/bounds renders (`RENDER_MAX_CONCURRENCY`/`RENDER_MAX_QUEUE`), `renderPNG` resolves slim/classic model, calls the `skintype.RenderFunc`, reframes (`imgutil.Reframe`), encodes PNG (`imgutil.EncodePNG`), computes ETag, caches 5min (unless degraded), responds with `Cache-Control`/`Server-Timing`.
7. Unknown players get bundled Steve (`assets.Steve`) or 404/503 with `?default=404`; consumers display found `Source` metadata (`X-Skin-Model` on `/skin`).

Cape path: `/cape/{player}` and `/capefront/{player}` use `service.LookupCape` → `CapeProvider.FetchCape` → raw PNG or cropped front face. Trace path: `/trace/{player}` → `service.Trace` (cache bypass, up to `TRACE_CONCURRENCY` concurrent slots (default 4), 15s timeout) + per-type render timings.

## Repository Directory Map

| Directory | Responsibility | Link |
|---|---|---|
| `cmd/` | Executable entry points. | [View Map](cmd/codemap.md) |
| `cmd/skinapi/` | Process entry point and dependency wiring. | [View Map](cmd/skinapi/codemap.md) |
| `internal/` | All module-internal packages (layered architecture overview). | [View Map](internal/codemap.md) |
| `internal/api/` | HTTP routing, validation, render cache/scheduler, capes, status, metrics, trace endpoint. | [View Map](internal/api/codemap.md) |
| `internal/assets/` | Embedded default Steve skin fallback. | [View Map](internal/assets/codemap.md) |
| `internal/bench/` | Test-only golden render hashes and benchmarks (no folder map: tests are excluded from codemap tracking). | — |
| `internal/cache/` | Generic sharded TTL+LRU in-memory cache with cost budget and grace period. | [View Map](internal/cache/codemap.md) |
| `internal/config/` | Environment-variable config loader and defaults. | [View Map](internal/config/codemap.md) |
| `internal/diskcache/` | Persistent file-per-key cache with size-budget trimming. | [View Map](internal/diskcache/codemap.md) |
| `internal/imgutil/` | NRGBA crop/scale/composite helpers and fast PNG encoder. | [View Map](internal/imgutil/codemap.md) |
| `internal/metrics/` | Provider counters, EWMA latency, phase timings, Prometheus output. | [View Map](internal/metrics/codemap.md) |
| `internal/provider/` | Skin source interfaces, capabilities, registry and helpers. | [View Map](internal/provider/codemap.md) |
| `internal/provider/all/` | Provider manifest (blank imports). | [View Map](internal/provider/all/codemap.md) |
| `internal/provider/blessing/` | Shared Blessing Skin CSL+Yggdrasil client. | [View Map](internal/provider/blessing/codemap.md) |
| `internal/provider/blessingskin/` | Blessing Skin provider (ID 6). | [View Map](internal/provider/blessingskin/codemap.md) |
| `internal/provider/drasl/` | Drasl provider (ID 5, `DRASL_URL`). | [View Map](internal/provider/drasl/codemap.md) |
| `internal/provider/elyby/` | Ely.by provider (ID 2). | [View Map](internal/provider/elyby/codemap.md) |
| `internal/provider/extrasites/` | Extra Blessing Skin servers from `EXTRA_BLESSING_SITES` (IDs 8/9). | [View Map](internal/provider/extrasites/codemap.md) |
| `internal/provider/httpx/` | Shared provider HTTP client: retries, caps, status mapping, breaker. | [View Map](internal/provider/httpx/codemap.md) |
| `internal/provider/littleskin/` | LittleSkin provider (ID 7). | [View Map](internal/provider/littleskin/codemap.md) |
| `internal/provider/mojang/` | Mojang provider (ID 1) with UUID/profile caches and singleflight. | [View Map](internal/provider/mojang/codemap.md) |
| `internal/provider/skmedix/` | SKMedix provider (ID 4) incl. offline UUIDs. | [View Map](internal/provider/skmedix/codemap.md) |
| `internal/provider/tlauncher/` | TLauncher provider (ID 3) with SSRF-safe texture fetches. | [View Map](internal/provider/tlauncher/codemap.md) |
| `internal/provider/yggdrasil/` | Shared Yggdrasil/authlib-injector client (name, UUID, cape, texture ID). | [View Map](internal/provider/yggdrasil/codemap.md) |
| `internal/ratelimit/` | Per-key fixed-window rate limiter. | [View Map](internal/ratelimit/codemap.md) |
| `internal/service/` | Lookup pipeline: provider racing, SWR cache, breaker, disk fallback, prewarm, trace. | [View Map](internal/service/codemap.md) |
| `internal/site/` | Embedded site serving (gzip/ETag/CSP, origin substitution). | [View Map](internal/site/codemap.md) |
| `internal/site/static/` | Docs/live-tracer/playground HTML/CSS/JS and vendored skinview3d bundle. | [View Map](internal/site/static/codemap.md) |
| `internal/skin/` | Skin value type, PNG validation/decoding, HD factor, model/legacy helpers. | [View Map](internal/skin/codemap.md) |
| `internal/skintype/` | Skin-type interfaces, registry, and query param parsing. | [View Map](internal/skintype/codemap.md) |
| `internal/skintype/all/` | Skin-type manifest (blank imports). | [View Map](internal/skintype/all/codemap.md) |
| `internal/skintype/flat/` | Pixel renderers: avatar, bust, body, pfp. | [View Map](internal/skintype/flat/codemap.md) |
| `internal/skintype/iso/` | Software 3D renderers: 3dpfp, isohead, isobust, isobody. | [View Map](internal/skintype/iso/codemap.md) |
| `internal/skintype/raw/` | Raw texture pages: skin, download. | [View Map](internal/skintype/raw/codemap.md) |
| `internal/skintype/styled/` | Styled pixel renderers: mini, drops. | [View Map](internal/skintype/styled/codemap.md) |
| `internal/skintype/testutil/` | Shared HD-skin test helper for the skintype golden tests. | [View Map](internal/skintype/testutil/codemap.md) |
| `internal/skintype/viewer/` | Interactive 3D viewer page `/3d/{player}`. | [View Map](internal/skintype/viewer/codemap.md) |

## Integration (Cross-Package Connections)

| From | To | Connection |
|---|---|---|
| `cmd/skinapi/main.go` | `internal/config`, `internal/service`, `internal/diskcache`, `internal/api`, `provider/all`, `skintype/all` | Composition root; blank imports trigger registration. |
| `internal/api` | `internal/service` | `Lookup`, `LookupCape`, `Order`, `Peek`, `Trace`, `Default`. |
| `internal/api` | `internal/skintype` | `Get`, `Names`, `Renderer.Prepare`, `Page.Serve`, `renderPNG`. |
| `internal/api` | `internal/site` | `Serve`, `ServeIndex`, `WantsHTML`. |
| `internal/api` | `internal/provider` | `All`, `ParseUUID`, capability checks in `providersStatus`. |
| `internal/api` | `internal/metrics`, `internal/ratelimit`, `internal/cache`, `internal/imgutil` | Metrics/status/phase timing, IP limiting, render cache, framing/encoding. |
| `internal/service` | `internal/provider`, `internal/skin`, `internal/cache`, `internal/diskcache`, `internal/metrics`, `internal/assets` | Racing providers, caching, disk persistence, latency EWMA, default skin. |
| `internal/provider/*`, `internal/service`, `internal/api`, `internal/skintype/*` | `internal/skin` | Shared value model (`Skin`, sentinel errors, `Decode`, model/HD helpers) used by every layer. |
| `internal/api` | `internal/skin` | `resolve`/`serveImage`/cape handlers consume `*skin.Skin` and validate `skin.ValidCape`. |
| `internal/service/query.go` | providers via interfaces | `Fetch`, `FetchUUID`, `FetchTextureID`, `FetchCape`, `AcceptsName`. |
| `internal/provider/*` | `internal/provider/httpx`, `internal/skin`, (`blessing`/`yggdrasil`) | HTTP fetching, decoding/validation, shared server clients. |
| `internal/provider/blessing` | `internal/provider/yggdrasil` | Fallback for CSL misses, UUID, texture IDs, capes. |
| `internal/provider/yggdrasil` | `internal/provider/httpx` | Name lookup POST, profile/texture GETs. |
| `internal/skintype/*` | `internal/skin`, `internal/imgutil`, `internal/skintype` | Renderers use decoded skin + helpers; register via `init()`. |
| `internal/site/static/script.js` | `internal/api` HTTP endpoints | Fetches `/providers`, `/timings`, `/trace`, images, 3D viewer; `TYPES`/`PARAMS` mirror `skintype` renderers. |
| `internal/skintype/viewer` | `internal/site` (bundle), `internal/api` (`/skin`, `/cape`) | Viewer HTML loads `/skinview3d.bundle.js` and fetches skin/cape endpoints. |

## Excluded from Codemap Tracking

The codemap change detector intentionally omits tests, documentation and vendored assets; these locations are still real parts of the repo:

- `**/*_test.go` including the test-only `internal/bench/` package (`TestRenderHashes` golden render digests, `BenchmarkRender`/`BenchmarkEncode*`).
- `internal/site/static/skinview3d.bundle.js` — vendored minified skinview3d bundle used by `/3d`; unlike the four hand-written static files (`index.html`, `script.js`, `styles.css`, `favicon.svg`), it is not tracked/hashed because minified code only adds noise.
- `internal/site/README.md`, `README.md`, `LICENSE`.
- `.github/workflows/run-task.yml` — documented above in Root Assets, but `.slim/codemap.json` hashes cannot include dot-directories because the codemap file walker skips hidden folders.

## Key Invariants & Gotchas

- Registering a provider requires both `provider.Register` in `init()` and a blank import in `internal/provider/all/all.go`; same for skin types and `internal/skintype/all/all.go`.
- Provider ordering is `cfg.Providers` order, overridden by distinct digit `?priority=` IDs; unlisted providers follow as fallbacks. Provider IDs are fixed (1..7, extras 8/9).
- `skin.ErrNotFound` vs wrapped `skin.ErrUnavailable` semantics drive caching (`not found` miss TTL vs `unavailable` 20s and degraded default-skin responses); never cache a degraded fallback as the player's skin.
- Error vs cache: `?default=404` turns unknown into 404 and unavailable into 503 (`Retry-After: 20`); default behavior serves bundled Steve with short degraded caching.
- `@name.param=value` query exceptions are resolved before building cache keys; `@name.type=` rewrites path to keep render-cache keys canonical.
- Site CSP (`style-src 'self'`) forbids inline `style` attributes in `script.js`; use `element.style`.
- Tests exist across `internal/*` (`*_test.go`), including race/SWR/HD/benchmarks; they are excluded from codemap tracking but exercise behavior in this repo. `metrics.Reset()` exists for test isolation.
