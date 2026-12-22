# Skin API

A self-hosted Minecraft skin rendering API written in Go. Give it a player name or UUID and it returns an avatar, bust, full body, isometric render or an interactive 3D viewer.

- Skin sources (providers) and render styles (skin types) are plugins that register themselves; the core never names a concrete one.
- Sources are queried in priority order with a staggered fallback, so a slow or dead source does not stall a request.
- Results are cached in memory and, optionally, on disk. There is no external database.
- A docs page, live lookup tracer and playground are served at `/`. The "How it works (live)" tab shows each source's timeline for a real lookup and the current source health.

## Quick start

```bash
docker compose up --build        # http://localhost:8080
DISABLE_SITE=true docker compose up --build   # API only, no website
# or, with Go 1.27.5+
go run ./cmd/skinapi
```

Try it:

```
http://localhost:8080/avatar/Notch/128
http://localhost:8080/bust/Notch
http://localhost:8080/3d/Notch
```

## Endpoints

Image types: `avatar`, `bust`, `body`, `pfp`, `3dpfp`, `isohead`, `isobust`, `isobody`, `mini`, `drops`.

```
GET /{type}/{username|uuid}[/{size}][.png]  size 8-512 (or ?size=); a UUID works with or without dashes
GET /{username}/{size}                    shorthand for avatar
GET /3d/{username}                        interactive 3D viewer (?animation=walk|run|idle|wave|fly|crouch|none, rotate=false, bg=transparent|RRGGBB)
GET /skin/{username}                      raw texture, X-Skin-Model: slim|classic
GET /download/{username}                  raw texture as a file
GET /cape/{username}                      raw cape texture (404 when none; shown by default on 3D types, cape=0 hides it)
GET /capefront/{username}[/{size}]        the outside of the cape as an image
GET /trace/{username}                     runs one uncached lookup and returns what each source did and when (?priority=); used by the live docs tab
GET /providers                            sources with priority digit, capabilities and recent health
GET /metrics                              Prometheus metrics
GET /health
```

Defaults: avatar 64, bust and body 100, pfp/mini/drops 128, 3dpfp and iso types 256.

Query parameters:

- `scale` (0.1-4), `x`, `y` (-2048..2048 px): zoom and move the figure inside the image.
- `model=slim|classic`: override the arm model (body, bust, 3D, mini, drops).
- `outline=on|off`: drops only; `off` removes the darkened outline around the head, arms and legs.
- `view=front|back`, `mirror=left|right`: bust, body, pfp, mini, drops.
- `yaw` (-360..360), `pitch` (-90..90): camera for 3dpfp and iso types.
- `hat`, `jacket`, `sleeves`, `pants`, `lsleeve`, `rsleeve`, `lpants`, `rpants` (`0` hides): bust, body, pfp, 3D, mini, drops. `aa` (off, or 1-4): 3D, mini, drops.
- `priority=213`: provider order by digit (1 Mojang, 2 Ely.by, 3 TLauncher, 4 SKMedix, 5 Drasl, 6 Blessing Skin, 7 LittleSkin, 8 and 9 extra Blessing Skin servers when configured); unlisted providers follow as fallbacks.
- `@name.param=value`: per-player exception inside the URL, so one template can serve everyone: `/bust/{player}?scale=1&@Notch.scale=2&@jeb_.priority=32`. For that player (any case) it replaces the plain parameter; for others it is ignored. `@name.type=body` swaps the image type for that player (`/bust/{player}?@Notch.type=body`). It works for any parameter on images, 3D, capes and `/trace`, and must come after the `?` (an `@` in the path is an invalid username). The docs page has a section on it and the playground has an "Exception for player" field. Brace shorthand: `@Notch{type=bust,view=front,size=120}` sets several parameters for one player (comma-separated); blocks concatenate — `?@Notch{type=bust}@jeb_{type=drops,size=82}`.
- `default=404`: 404 for unknown players instead of the bundled Steve skin.

HD skins (128x128, 256x256, ... up to 512x512, as served by LittleSkin and Blessing Skin) are rendered at full detail by avatar, bust, body and the 3D/iso types; pfp, mini and drops are pixel-art styles and sample them down to 64x64. `skin` and `download` return the original texture.

UUID lookups are answered by Mojang, SKMedix, Drasl, Blessing Skin and LittleSkin; Ely.by and TLauncher only know names and are skipped. Offline-mode UUIDs resolve only on SKMedix.

`tid:123` (as the player) serves skin library texture 123 from LittleSkin or Blessing Skin; capes and private textures are 404.

Responses carry `Cache-Control` and `ETag` (304 on match). Limits: 120 requests/min per IP (429), render queue overflow returns 503.

## Configuration

| Variable | Default |
|---|---|
| `PORT` | `8080` |
| `PROVIDERS` (default order) | `mojang,elyby,skmedix,tlauncher,drasl,blessingskin,littleskin` |
| `RATE_LIMIT_PER_MINUTE` (0 = off) | `120` |
| `GLOBAL_RATE_LIMIT_PER_MINUTE` (requests/min for the whole deployment, 0 = off; cheap 429s that absorb floods before any render or lookup work) | `24000` |
| `LOOKUP_BUDGET_PER_MINUTE` (uncached provider lookups/min, 0 = off; caps how many brand-new names hit upstream sources — known players keep rendering from cache; each lookup may ask several providers, so a flood of unknown names multiplies this several-fold upstream) | `450` |
| `LOOKUP_MAX_CONCURRENT` (parallel provider lookups, 0 = off) | `64` |
| `BREAKER_FAILURES` (consecutive provider failures that open the circuit, min 1) | `10000` |
| `BREAKER_COOLDOWN_SECONDS` (how long an opened circuit waits before its half-open probe; one probe at a time, 0 = no cooldown) | `30` |
| `RENDER_MAX_CONCURRENCY` | CPU count |
| `RENDER_MAX_QUEUE` | 16 x concurrency |
| `DRASL_URL` (base URL of a Drasl instance; `off` disables Drasl) | `https://drasl.unmojang.org` |
| `EXTRA_BLESSING_SITES` (up to two more Blessing Skin http/https server URLs, comma separated; invalid URLs are skipped; priority 8 and 9, added last) | unset |
| `CACHE_DIR` (persistent cache, empty = memory only) | `cache` (`/data/cache` in Docker, a volume) |
| `CACHE_MAX_MB` (oldest entries are deleted above this; `0` disables the disk cache) | `512` |
| `MISS_TTL_SECONDS` (how long a player no source knew is remembered) | `300` |
| `PROVIDER_STAGGER_MS` (head start before the next source is asked too) | `300` |
| `DISABLE_SITE` (`true` serves only the API: no docs page, no `/trace` or `/timings`; `/` returns the JSON index and the 3D viewer still works) | `false` |
| `LOG_FORMAT` (`json` for structured logs) | text |
| `TRUST_PROXY` (`true`/`1`/`yes`/`on` enables trusting X-Forwarded-For; anything else off; only enable behind a proxy that overwrites X-Forwarded-For — direct exposure lets clients forge rate-limit identities) | `false` |
| `METRICS_TOKEN` (hides upstream error details on `/providers` and `/trace` unless given as `Authorization: Bearer …` or `?token=`) | _(unset)_ |
| `TRACE_CONCURRENCY` (max concurrent `/trace` lookups; each bypasses the cache and still consumes the lookup budget) | `4` |

`BREAKER_FAILURES`, `BREAKER_COOLDOWN_SECONDS`, and `DRASL_URL` are read from the environment directly (the breaker knobs at startup, `DRASL_URL` per request) rather than through `config.Config`.

Lookups: sources are asked in priority order, but the next one is also started after `PROVIDER_STAGGER_MS`, or at once when the previous says "not found". The first source in order that has a skin wins, so the answer is the same as asking one by one, only faster. Results are kept in memory (10 minutes for skins, 5 for misses) and on disk; when every source is down, an older copy on disk is served instead of an error.

One busy client (a Discord bot, say) is a single IP to `RATE_LIMIT_PER_MINUTE` — raise that knob for it, or set it to `0` and rely on `GLOBAL_RATE_LIMIT_PER_MINUTE` plus `LOOKUP_BUDGET_PER_MINUTE`, which absorb floods deployment-wide while cached players keep rendering.

## Deploying

The Docker image is a static binary on a distroless non-root base. On Railway, a persistent skin cache needs a volume mounted at `/data` and `RAILWAY_RUN_UID=0` so the non-root user can write to it. If `CACHE_DIR` is missing or not writable, the service runs with the in-memory cache only.

### Rendering capacity (plan for bursts)

Flat renderers (avatar, bust, body, pfp, mini, drops) are fast: ~0.4–1.5 ms at 512 px. Iso/3D renderers (isohead, isobody, isobust, 3dpfp) do software 3D rasterization and take ~25–45 ms each at 512 px on a modern core — 30–90× slower. Under a burst of 3D requests the render queue fills and the server returns 503 with `Retry-After: 1`.

Tune for your traffic:

- `RENDER_MAX_CONCURRENCY` (default CPU count): how many renders run in parallel. Lower it if 3D bursts saturate CPU and starve flat renders.
- `RENDER_MAX_QUEUE` (default 16× concurrency): max waiting requests before 503. Increase it to absorb spikes, or decrease it to shed load faster.
- On single- or dual-core deployments, consider `RENDER_MAX_CONCURRENCY=1` and a small queue to keep latency predictable.

Flat and 3D renders share the same queue. If you expect heavy 3D traffic, dedicate a separate deployment with its own queue, or cap 3D max size via a reverse proxy.

## Project layout

```
cmd/skinapi            entry point
internal/api           HTTP routing, rate limiting, scheduling
internal/service       lookup pipeline: ordering, stagger, stale-while-revalidate, circuit breaker
internal/provider      skin sources (one package each) and the registry
internal/skintype      renderers (avatar, bust, body, iso, 3D viewer, ...) and the registry
internal/cache, diskcache   memory and disk caches
internal/site          embedded docs, live tracer and playground
```

## Development

```bash
go vet ./...
go test -race ./...
```

## Adding a provider

1. Create `internal/provider/<name>/` with a type implementing `provider.Provider` (`Name`, `ID`, `Fetch`).
2. Call `provider.Register` in its `init()`.
3. Add one blank import to `internal/provider/all/all.go`.

## Adding a skin type

Implement `skintype.Renderer` (an image) or `skintype.Page` (custom response), call `skintype.Register` in `init()`, and add a blank import to `internal/skintype/all/all.go`. The API layer handles size, framing, caching, scheduling and ETags for renderers.

## Credits

The 3D renderer and pfp style are ported from [tinybrickboy/mcskin-api](https://github.com/tinybrickboy/mcskin-api) (MIT). The 3D viewer page loads [skinview3d](https://github.com/bs-community/skinview3d) (MIT). Not affiliated with Mojang, Microsoft or the skin providers.

