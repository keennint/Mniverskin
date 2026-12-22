# internal/service/

## Responsibility

The lookup pipeline: resolve a player/cape across providers in priority order with staggered fallback, request coalescing, TTL memory cache with stale-while-revalidate, disk persistence/stale fallback, circuit breaker, popularity-based prewarm, and cache-bypassing traces.

## Design

- `Service` fields: `order []provider.Provider`, generic result cache (`cache.Cache[Result]`, 256MB budget, cost = PNG+image pixels+cape+1024), `inflight map[string]*call` singleflight, `steve *skin.Skin`, `disk *diskcache.Store`, `stagger`, `adaptive`, `br breaker`, `missTTL`, `budget`, `slots`, `hot sync.Map` + count.
- `Result{Status Found|NotFound|Unavailable, Skin, Cape, swr}`.
- `New(names)` resolves names through `provider.Get`, errors on unknown/empty, decodes `assets.Steve`. Setters: `SetDisk`, `SetStagger`, `SetAdaptive`, `SetMissTTL`, `SetLookupLimits`; `Default()` returns the bundled Steve skin.
- Keying: skin keys normalize UUIDs (dashed/plain share keys), lowercase the player, and append `":"+orderKey(order)`; `Lookup`, `Peek`, and `Trace` all build keys this way (Trace uses it only to report cache state). `LookupCape` uses the same key with a `cape\x00` prefix so cape keys cannot collide with skin keys for player names containing `:`. `orderKey` is concatenated provider IDs. `Order(priority)` parses distinct priority digits over the configured order, appending unlisted providers; invalid/repeated digits → false.
- `do`: fresh cache hit → `cache_hits_total`; stale healthy hit (`swr`) → `stale_while_revalidate_total` + background refresh; otherwise join/start inflight call.
- `start`: singleflight map; registers `hotKey` up to `maxHot` (5000); launches `run` with a context detached from callers.
- `run`: 25s timeout; checks disk (fresh Found <10min / NotFound <missTTL → `disk_cache_hits_total`; older Found becomes stale fallback); on memory miss runs query (`lookups_total`), falls back to stale result when Unavailable (`stale_served_total`), writes non-degraded successes to disk; TTL selection: Found+degraded/Unavailable 20s, NotFound `missTTL` (default 5min), Found 10min; sets `swr` only for full-health Found; caches and releases waiters.
- `query.go`: `race[T]` asks providers in order, launching provider `i` after `began[i-1]` plus `wait(order[i-1])` (fixed stagger or adaptive `clamp(1.25×EWMA, stagger/6, stagger*2)` from `metrics.Latency`), or immediately when the previous failed (`failed` channel), or simultaneously in `fan` mode (used when any `NameFilter` rejects the name, i.e. long-tail names). First successful provider in order wins; results collected in order. Skips via `errSkip` (missing capability / name filter), checks `s.br.allow`, records breaker and metrics with outcomes found/not_found/failed; `ctx` cancellation marks unavailable. `query` dispatches by input: `tid:` → `TextureIDProvider.FetchTextureID`; parsed UUID → `UUIDProvider.FetchUUID`; name → `NameFilter.AcceptsName` then `Provider.Fetch`; stamps `sk.Source`. `queryCape` uses `CapeProvider.FetchCape` and returns NotFound for `tid:`.
- `breaker.go`: `breaker` per-provider consecutive failure counter; 1500 failures (`BREAKER_FAILURES`, min 1; a fast herd-effect cap, not a prolonged-outage detector) opens a 30s cooldown (`BREAKER_COOLDOWN_SECONDS`); open providers are skipped as `errBreakerOpen` (reported unavailable, never cached as miss). After cooldown one half-open probe is admitted (`allow` returns probe=true); while a probe is in flight other calls are skipped as `errBreakerOpen`, a failed probe re-opens immediately, and a successful probe resets/closes the circuit. Skipped or cancelled probes are released without recording an outcome (`release`); late results from pre-open calls are ignored. For prolonged-outage protection, set BREAKER_FAILURES higher.
- `disk.go`: binary entry format `'C'` (rejects pre-collision-fix `'B'` entries), status, flags (bit0 slim), source length, source, raw PNG; `diskGet`/`diskSet`; cape keys recognized by the `cape\x00` prefix.
- `prewarm.go`: `StartPrewarm(ctx, every)` ticks `prewarm`: decayed hit score (`score/2 + hits`), evicts keys idle 40 passes, refreshes keys with score ≥3 expiring within 45s (`prewarm_refreshes_total`).
- `trace.go`: `Trace(ctx, player, priority)` normalizes UUIDs and uses the same lookup key to report the cache state a normal request would hit, then runs `query` directly (bypasses cache, writes nothing); it still claims lookup admission via `admit()` (a shed trace returns `unavailable` and increments `lookups_shed_total`). Records `TraceEvent`s via context `tracer` in `note` (outcomes found/not_found/error/skipped/breaker_open/cancelled), reports order, stagger, total ms, and `not_asked` providers; returns the found `*skin.Skin` for render timing.

## Flow

`api.resolve → service.Lookup → do → (cache | singleflight run) → query → race → provider.Fetch* → skin.Skin` → cached in memory/disk and returned as `Result`.

- Flood admission in `run`: a cache hit never consumes quota; an uncached lookup must pass `admit()` — a `LOOKUP_MAX_CONCURRENT` slot plus a `LOOKUP_BUDGET_PER_MINUTE` token — or is shed as `Unavailable` (short TTL, stale fallback still served). `api.New` applies the env values via `SetLookupLimits`.

## Integration

- Uses: `provider` registry/interfaces, `skin`, `cache`, `diskcache`, `metrics`, `assets`, `config`.
- Called by: `internal/api` (`Order`, `Lookup`, `LookupCape`, `Peek`, `Trace`, `Default`) and `cmd/skinapi/main.go` (configuration setters, `StartPrewarm`, `SetDisk`).
- Tests cover race, breaker, SWR, touch/disk, trace in this folder.
