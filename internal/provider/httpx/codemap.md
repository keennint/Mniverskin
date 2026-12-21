# internal/provider/httpx/

## Responsibility

Shared HTTP client for providers: timeouts, capped reads, retries, status→error mapping, User-Agent, connection pooling, and a small per-client circuit breaker (`package httpx`, `httpx.go`).

## Design

- `Client{name, http, ua, fails, openTil, probing}`; `New(name, timeout, userAgent)` uses a package-level shared `http.Transport` tuned for bursts (512 max idle conns, 64 per host, 90s idle timeout, HTTP/2). `NewWithHTTP` wraps a custom client (tests, TLauncher safe client). Default UA `SkinAPI/1.0`.
- Local circuit breaker: while closed (`openTil` zero) every request is admitted concurrently; 10,000 consecutive `record(false)` failures (a prolonged hard outage, not a rate-limit burst) open the client for 30s. After cooldown one probe (`probing`) is admitted; a failed probe reopens immediately, a successful probe closes the circuit. Late results from pre-open requests are ignored while open; context cancellation releases the probe without counting as a failure (`record(probe, ok)` / `release(probe)`). While open, requests fail immediately with `ErrUnavailable`.
- `Get(ctx, url)`: up to 2 attempts on network error or 5xx, with a 200ms context-aware pause. Status mapping:
  - 429, 5xx → retry (5xx) then `ErrUnavailable`; 401/403/407/408/425/3xx → `ErrUnavailable` (record false).
  - 404/410/204 and other 4xx → `skin.ErrNotFound` (record true).
  - 2xx → returns response body (caller closes).
- `GetBytes(ctx, url, limit)`: capped body via `readCapped` (`io.LimitReader(limit+1)` → `skin.ErrTooLarge`).
- `Texture(ctx, url, slim)`: downloads with `skin.MaxTextureBytes`, decodes via `skin.Decode`; size errors propagate `ErrTooLarge` (logged), bad downloads/textures become `ErrNotFound`.
- `Cape(ctx, url)`: downloads with `skin.MaxBytes`, validates `skin.ValidCape`; bad textures → `ErrNotFound`.
- `Do(req, limit)`: one-shot request path (POST) with same breaker/status mapping/cap, used by Yggdrasil name lookup and skin library calls.
- `SafeTextureURL(raw)`: validates texture URLs from upstream servers; rejects private/link-local/reserved IPs, localhost/*.local/*.internal domains, non-http(s) schemes, and userinfo; upgrades http to https.
- `SafeTextureClient(timeout)`: `http.Client` with dial-time IP blocking (anti DNS rebinding) and redirect validation via `SafeTextureURL`. Used by Mojang, TLauncher, Ely.by.
- `SameHostClient(timeout, host)`: `http.Client` that allows redirects only within the same host; no dial-time IP block (so self-hosted/intranet Blessing Skin instances work). Used by Blessing Skin, LittleSkin, and Yggdrasil-based providers.

## Flow

Every provider call goes through `httpx.Client` → on failure returns typed `skin.ErrNotFound`/`skin.ErrUnavailable`, which `service.race` uses for breaker/metrics and outcome classification.

## Integration

- Consumers: `mojang`, `elyby`, `skmedix`, `tlauncher`, `blessing` (via `Site`), `yggdrasil`.
- Depends on `internal/skin` errors/decoders and `skin.ValidCape`.
- Tests in `httpx_test.go` and `retry_test.go` cover error mapping, retry attempt counts, breaker recording/fail counting, and the 429-immediate / ≥500-retry semantics.
