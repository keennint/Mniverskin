# internal/ratelimit/

## Responsibility

Per-key fixed-window request limiter (`Limiter`, `New`, `Allow`).

## Design

- One `window{start time.Time, n int}` per key in a mutex-guarded map.
- Window length is 1 minute; on first request or expiry a new window starts.
- Stale windows are swept opportunistically at most once per minute (inside the same lock).
- `limit <= 0` (or nil limiter) allows every request.

## Flow

`api.limit` creates `ratelimit.New(cfg.RateLimitPerMinute)` and calls `l.Allow(clientIP(cfg, r))` for every non-unlimited path; denial returns HTTP 429 with `Retry-After: 60`.

## Integration

- Consumer: `internal/api/api.go` (`limit`, `clientIP`).
- Configured by `RATE_LIMIT_PER_MINUTE` through `internal/config`.
- Unit tests in `ratelimit_test.go`.
