# AGENTS.md

Guidance for coding agents working in this repository (module `skinapi`, Go 1.27.5).

## Repository Map

A full codemap is available at `codemap.md` in the project root.

Before working on any task, read `codemap.md` to understand:
- Project architecture and entry points
- Directory responsibilities and design patterns
- Data flow and integration points between modules

For deep work on a specific folder, also read that folder's `codemap.md` (one exists in each package folder, e.g. `internal/service/codemap.md`, `internal/api/codemap.md`, `internal/provider/mojang/codemap.md`, `internal/skintype/iso/codemap.md`, `internal/site/static/codemap.md`). Tests (`*_test.go`, including test-only `internal/bench/`), vendored `skinview3d.bundle.js`, and root docs are intentionally excluded from codemap tracking; see the root map's "Excluded from Codemap Tracking".

## Quick Commands

```bash
go run ./cmd/skinapi             # run locally (default :8080)
go vet ./...                     # static checks
go test -race ./...              # full test suite (README's required check)
go test -race ./internal/service # focused package test
docker compose up --build        # build/run container
```

## Architecture at a Glance

The core never names a concrete provider or skin type; both are plugins registered from `init()` and loaded via manifests.

- **Entry point:** `cmd/skinapi/main.go` loads `internal/config`, builds `service.New(cfg.Providers)`, configures stagger/miss TTL/prewarm/disk cache, then serves `api.New(cfg, svc)`.
- **HTTP layer:** `internal/api` — routes, validation, `@name.param` exceptions, image render cache, render scheduler, rate limiting, capes, `/providers`, `/metrics`, `/timings`, `/trace`. `internal/site` serves the embedded docs/playground.
- **Lookup pipeline:** `internal/service` — priority order + staggered provider racing (adaptive stagger from `metrics.Latency`), singleflight, TTL cache with SWR, stale disk fallback, circuit breaker, prewarming, cache-bypassing trace.
- **Providers:** `internal/provider` registry/interfaces (`Provider`, `NameFilter`, `UUIDProvider`, `CapeProvider`, `TextureIDProvider`); concrete packages in subfolders; helpers `httpx`, `blessing` (Blessing Skin CSL+Yggdrasil), `yggdrasil`; manifest `provider/all`.
- **Skin model:** `internal/skin` (`Skin`, `Decode`, HD factor `K`, `Base`, `Legacy`, `LooksSlim`, `HatFullyOpaque`, `ParseModel`, `ValidCape`, sentinel errors). `internal/imgutil` has NRGBA helpers and the fast PNG encoder.
- **Skin types:** `internal/skintype` registry/interfaces (`Renderer` vs `Page`, `Smooth`, `Params` validators); renderers in `flat` (avatar/bust/body/pfp), `iso` (3dpfp/isohead/isobust/isobody), `styled` (mini/drops), pages in `raw` (skin/download) and `viewer` (3d); manifest `skintype/all`.
- **Infrastructure:** `internal/cache` (sharded TTL+LRU), `internal/diskcache` (file-per-key), `internal/ratelimit` (fixed-window per IP), `internal/metrics` (counters, EWMA, phases, Prometheus), `internal/site` + `site/static` (docs/playground UI and vendored skinview3d bundle).

### Request Connection Map

```
GET /{type}/{player}
  api.New middleware (headers → accessLog → limit)
  → api.dispatch → applyPlayerParams → api.serve
  → serveImage (size/frame/Prepare, render cache key)
  → api.resolve → service.Lookup → do → cache | singleflight run → query → race
  → provider.Fetch / FetchUUID / FetchTextureID → httpx → skin.Decode
  → service cache (memory + disk)
  → scheduler.run (bounded, coalesced) → renderPNG (RenderFunc → imgutil.Reframe → EncodePNG)
  → ETag / Cache-Control / Cache 5min → PNG
Page types (skin, download, 3d): resolve (if NeedsSkin) → Page.Serve
Capes: /cape, /capefront → service.LookupCape → CapeProvider.FetchCape
Trace: /trace/{player} → service.Trace (bypass cache, events, per-type render timings)
Status: /providers (provider.All + metrics.Providers), /metrics (metrics.Write), /timings (metrics.Phases)
```

## Extension Recipes

### Add a provider
1. Create `internal/provider/<name>/<name>.go` implementing `provider.Provider` (`Name`, `ID`, `Fetch`), optionally `NameFilter`, `UUIDProvider`, `CapeProvider`, `TextureIDProvider`.
2. Register in `init()` via `provider.Register(...)`.
3. Add one blank import in `internal/provider/all/all.go`.
4. If env-configurable, mirror in `internal/config/config.go` (and `docker-compose.yml` / README).
5. Return `skin.ErrNotFound` for unknown players and wrapped `skin.ErrUnavailable` for outages/rate limits; use `internal/provider/httpx` for retries/caps/status mapping.

### Add a skin type
1. Implement `skintype.Renderer` (`Name`, `DefaultSize`, `Prepare(Params)`) or `skintype.Page` (`Name`, `NeedsSkin`, `Serve`) in a package under `internal/skintype/`.
2. Register via `skintype.Register` in `init()`, add blank import to `internal/skintype/all/all.go`.
3. Use `skintype.Params` validators (`ViewMirror`, `Layers`, `Angle`, `Flag`) so bad input → `skintype.Error` → HTTP 400.
4. Optionally implement `Smooth() bool` for 3D styles (API re-renders larger when scaled).
5. Update `TYPES`/`PARAMS` in `internal/site/static/script.js` and endpoint docs in `README.md` so the docs/playground stay in sync.

### Add config or a route
- Config: add field + `envInt/ env` read in `internal/config/config.go`, document in README table, wire in `cmd/skinapi/main.go` or `internal/api`.
- Route: add handler in `internal/api/api.go` (`New`); check `unlimited` map if it should bypass rate limiting.

## Important Invariants

- **Registry via blank imports:** new provider/skin-type packages must be added to their `all` manifest or they silently never register.
- **Error semantics:** `skin.ErrNotFound` → miss (short negative TTL); `skin.ErrUnavailable` → outage (degraded default skin or 503 with `?default=404`, short 20s cache, circuit breaker input). Don't cache degraded fallback as a player's real skin.
- **Priority digits:** 1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix, 5 Drasl, 6 Blessing Skin, 7 LittleSkin, 8/9 extra Blessing sites. `service.Order` rejects duplicates/unknown digits.
- **Per-player exceptions:** `applyPlayerParams` must run before building any cache key; `@name.type` rewrites the path so render-cache entries stay canonical.
- **HD skins:** `skin.Skin.K = width/64`; renderers crop/scale with K; pixel-art helpers use `Base()` (64 grid). Texture limits: ≤4MiB, dimensions 64–1024, width multiple of 64, height = width or width/2.
- **Disk cache:** entries encode status/flags/source/PNG in `service/disk.go`; file store maps keys via SHA-256 paths and trims asynchronously.
- **Site CSP:** `style-src 'self'` in `internal/site/site.go`; JS must use `element.style`, never inline `style` attributes. API description lives once in `script.js` and feeds docs tables + playground.
- **Security:** TLauncher texture URLs are validated (https, no private/local IPs, dial-time IP check, redirect revalidation); Yggdrasil/Blessing clients restrict texture hosts; Blessing CSL hashes must be hex; usernames validated by `usernameRe` + max 36 runes.
- **Metrics/test isolation:** global metrics state; `metrics.Reset()` used by tests. `go test -race ./...` is the expected validation.

## Agent Ops Rules

- **Rescuing stuck subagents:** cancel the session → `git status`/`diff` to capture partial work → re-dispatch with the same brief plus "a previous attempt left these changes in the tree; keep what's correct, finish the rest" → validate before reconciling. Never rerun a brief from scratch when a usable partial diff exists.
- **Claims are claims:** council/review/agent findings are hypotheses, not evidence — re-verify each HIGH item against the actual source before dispatching fixes (one-line verdict: real / false / already-handled). Several "HIGH bug" lists have proven false on inspection.
- **Process safety:** when killing a local dev server use a bracket trick (`pkill -f "[s]kinapi"`) and keep the plain pattern string out of that same command — otherwise pkill matches the shell's own command line and kills the shell.
- **Pushing:** use `scripts/push-safe.sh` — dirty-tree guard, fetch, rebase onto `origin/main`, `go test -race ./...`, one-shot token push (never persisted in config).

## Where to Look First

| Task | Start here |
|---|---|
| Endpoint behavior / params / routes | `internal/api/api.go`, `internal/api/extra.go`, `internal/api/trace.go` |
| Provider ordering, caching, SWR, breaker | `internal/service/service.go`, `query.go`, `breaker.go`, `disk.go`, `prewarm.go` |
| Provider HTTP/error handling | `internal/provider/httpx/httpx.go`, `internal/provider/provider.go` |
| Rendering pipeline / framing / PNG | `internal/api/api.go` (`serveImage`, `renderPNG`), `internal/skintype/skintype.go`, `internal/imgutil/` |
| Skin decoding/HD/model detection | `internal/skin/skin.go` |
| Config/env vars | `internal/config/config.go`, `README.md` |
| Docs/playground UI/API metadata | `internal/site/static/script.js`, `index.html` |
| Tests | `*_test.go` alongside packages (race/SWR/HD/provider tests, `internal/bench/`) |

## Cloned Dependency Source

Read-only reference clones of upstream projects live in `.slim/clonedeps/repos/` (gitignored; tracked in `.slim/clonedeps.json`):

- [bs-community/skinview3d](https://github.com/bs-community/skinview3d) @ v3.4.2 — TypeScript source of the vendored `internal/site/static/skinview3d.bundle.js`; read `src/` for the SkinViewer/animation API the `/3d` page drives.
- [tinybrickboy/mcskin-api](https://github.com/tinybrickboy/mcskin-api) @ main — credited origin of the `iso` rasterizer and `pfp` style (MIT); use `internal/render/` for pixel-output diffs.

Never edit or commit from these clones; this repo's golden tests are ground truth.
