# internal/config/

## Responsibility

Environment-variable configuration loader (`package config`, `config.go`). No files or flags.

## Design

Single `Config` struct populated by `Load()` using helpers `env`, `envInt`, `split`, `isTrue`. Defaults are applied inline.

## Flow

`Load()` reads:

- `PORT` (default `8080`) → `Addr = ":" + PORT`
- `PROVIDERS` (default `mojang,elyby,skmedix,tlauncher,drasl,blessingskin,littleskin`) → `Providers []string` (comma-split, trimmed)
- `RATE_LIMIT_PER_MINUTE` (120; 0 disables) → `RateLimitPerMinute`
- `RENDER_MAX_CONCURRENCY` (CPU count, min 1) / `RENDER_MAX_QUEUE` (16× concurrency, min 1)
- `TRUST_PROXY` (opt-in: `true`/`1`/`yes`/`on` enables, anything else off) → `TrustProxy`
- `CACHE_DIR` (default `cache`), `CACHE_MAX_MB` (512)
- `PROVIDER_STAGGER_MS` (300), `MISS_TTL_SECONDS` (300)
- `LOG_FORMAT=json` → `LogJSON`, `DISABLE_SITE` truthy → `DisableSite`
- `METRICS_TOKEN`: upstream error details on `/providers` and `/trace` are visible only with this token
- `TRACE_CONCURRENCY` (default 4, min 1) → `TraceConcurrency`
- Flood protection, per deployment not per IP (a busy bot is one IP): `GLOBAL_RATE_LIMIT_PER_MINUTE` (24000; 0 off) → `GlobalRateLimitPerMinute`, `LOOKUP_BUDGET_PER_MINUTE` (450; 0 off) and `LOOKUP_MAX_CONCURRENT` (64; 0 off) → `LookupBudgetPerMinute`/`LookupMaxConcurrent` (applied to the service in `api.New` via `SetLookupLimits`)
- `BREAKER_FAILURES` (10000, clamped to ≥1) / `BREAKER_COOLDOWN_SECONDS` (30, 0 = no cooldown) are read directly by `service/breaker.go` and `provider/httpx` via `EnvInt` at init
- `EXTRA_BLESSING_SITES`: counts entries passing the same http/https-with-host check as `blessing.New` (`extraSiteOK`), then appends `extra1`/`extra2` (max 2, numbered over valid entries) to `Providers` if not already present.

`isTrue` accepts `1`, `true`, `yes`, `on` (case-insensitive).

## Integration

- Consumed by `cmd/skinapi/main.go` (wiring) and `internal/api/api.go` (`New`, `limit`, `clientIP`, middleware, `providersStatus` uses `cfg.Providers` order).
- `EXTRA_BLESSING_SITES` is also read directly by `internal/provider/extrasites` at `init()`; the names `extra1`/`extra2` must match.
