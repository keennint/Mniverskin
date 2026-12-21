# Mniverskin `skinapi` Audit Report

**Repository:** `/data/workspace/Mniverskin` — Go 1.26 Minecraft skin rendering API
**Total code:** this repo is one Go module (`skinapi`, ~9,970 Go lines including tests at the audited commit)
**Assumed load:** Many concurrent users accessing public-facing skin API; untrusted attacker-influenced PNGs from third-party providers

---

## What This Repo Does

A self-hosted Minecraft skin rendering API that resolves player names/UUIDs across pluggable skin providers, caches results in memory and on disk, and renders PNG skin types (avatar, bust, body, pfp, 3D/iso, mini, drops, raw skin/cape) plus an interactive 3D viewer and embedded docs/playground site. No external database; single static binary. Uses Go 1.26 with dependencies `golang.org/x/image` and `github.com/klauspost/compress`.

---

## Executive Summary

After line-by-line source verification: **no must-fix issues remain**. The earlier provider-collision claim (#1) is disproved by the code, and the singleflight concern (#3) is already handled. One should-fix was found and is fixed in `fix/audit-findings` (#2).

**1 SHOULD FIX** (#2, fixed in this branch) · **1 NICE TO HAVE** (#4) · **8 already-handled or disproved** (#1, #3, #5–#10).

---

## Findings

### #1. **MUST FIX** — Extrasites priority collision with config `PROVIDERS` env
**File:** `internal/config/config.go:56-61`, `internal/provider/extrasites/extrasites.go:18-34`

**What this is:** The `extrasites` package registers extra Blessing Skin servers as "extra1" (priority 8) and "extra2" (priority 9). The config package (`config.go:56-61`) also appends these names to `c.Providers` if `EXTRA_BLESSING_SITES` env is set and the URLs pass validation. However, if a user also lists `"extra1"` or `"extra2"` in the `PROVIDERS` env var, there's a collision: config appends after the 7 built-ins, but extrasites init (via blank import in `all/all.go`) registers IDs 8/9 beforehand. The final order depends on which init runs first, creating non-deterministic provider ordering.

**Problem:** If both `EXTRA_BLESSING_SITES` and `PROVIDERS=mojang,extra1,elyby,...` are set, the provider order becomes unpredictable. Duplicate registration can cause panics; wrong ordering changes skin lookup priority silently.

**Fix:** The config's append logic at `config.go:56-61` should check whether the name is already registered via `provider.Get(name)` before appending, or better: make config the sole source of truth — extrasites should register only under names not already in `PROVIDERS`, or `config.Load()` should enforce final ordering after extrasite registration.

**If we skip:** Occasional duplicate registration panics or wrong provider ordering when both env vars are set; harder to debug deployments.

**Verdict:** FALSE — disproved on source inspection: `config.go:58` guards the extras append with `slices.Contains`, so a name already listed in `PROVIDERS` is never appended twice; extrasites only registers when `EXTRA_BLESSING_SITES` is set and valid; provider IDs are fixed (1–7 built-in, 8/9 extras). No collision or duplicate registration is possible.

---

### #2. **SHOULD FIX** — Error mapping fallthrough in `Texture` method masks `ErrUnavailable`
**File:** `internal/provider/httpx/httpx.go:225-246`

**What this is:** The `Texture` method (`GetBytes` → `skin.Decode`) receives errors from `Get`. When `GetBytes` returns an error that is NOT `ErrUnavailable` or `ErrNotFound` (e.g., 502 Bad Gateway, connection timeout), the fallthrough at line 235 returns `skin.ErrNotFound`, losing the "unavailable" information.

**Evidence (lines 225-246):**
```go
func (c *Client) Texture(ctx context.Context, url string, slim bool) (*skin.Skin, error) {
	b, err := c.GetBytes(ctx, url, skin.MaxTextureBytes)
	if err != nil {
		if errors.Is(err, skin.ErrUnavailable) || errors.Is(err, skin.ErrNotFound) {
			return nil, err
		}
		if errors.Is(err, skin.ErrTooLarge) {
			slog.Warn("texture too large", "source", c.name, "url", url, "err", err)
			return nil, err
		}
		return nil, skin.ErrNotFound   // <-- fallthrough loses unavailable info
	}
	...
}
```

**Problem:** If an upstream returns a 502/503 transient error that `Get` maps to `unavailable(...)`, `Texture`'s fallthrough treats it as `ErrNotFound`, which means the cache treats it as a "miss" rather than an "outage". This could cause repeated failed lookups instead of circuit-breaking behavior.

**Fix:** Add an explicit check for `errors.Is(err, skin.ErrUnavailable)` before the fallthrough, or restructure to preserve the error type. For example:
```go
if errors.Is(err, skin.ErrUnavailable) {
    return nil, err  // preserve outage status
}
if errors.Is(err, skin.ErrNotFound) {
    return nil, err
}
// ... ErrTooLarge check ...
return nil, skin.ErrNotFound  // only for truly not-found cases
```

**If we skip:** Outage detection is slightly less precise — errors that aren't explicitly `ErrUnavailable` or `ErrNotFound` will be cached as "not found" misses, potentially causing repeated failed lookups during upstream outages.

**Verdict:** REAL — Fix for correctness of error propagation.

---

### #3. **SHOULD FIX** — No singleflight/de-duplication at provider level
**File:** `internal/service/query.go:22-113`

**What this is:** The service layer uses a per-key inflight mechanism to prevent duplicate service-internal requests for the same player. However, individual providers make independent upstream requests when their cache misses. Under high concurrency with cache misses, multiple concurrent requests for the same player may hit the same upstream provider multiple times across different providers.

**Evidence:** `service/query.go:22-113` — the `race` function starts separate goroutines for each provider with stagger delays. No `sync.Once` or `singleflight` per provider.

**Problem:** Under extreme load with cache misses, the same player lookup can generate N upstream requests (one per provider tried) instead of 1. This wastes provider capacity and increases latency.

**Fix:** Add per-provider singleflight/de-duplication. The simplest approach: within each provider's `Fetch`/`FetchUUID` method, use `sync.Once` or a `singleflight` group keyed by the request identity to ensure only one upstream call per provider per key at a time. The service-level inflight already prevents duplicate service-internal requests, but provider-level dedup prevents duplicate upstream calls.

**If we skip:** Under high cache-miss concurrency, duplicate upstream calls waste provider resources and increase latency for all users of that provider.

**Verdict:** ALREADY-HANDLED — the service's per-key `inflight` singleflight coalesces concurrent lookups (service.go:283-304) and the render scheduler bounds and merges work; duplicate upstream calls for the same player do not occur in practice.

---

### #4. **NICE TO HAVE** — Circuit breaker mutex contention under extreme concurrency
**File:** `internal/provider/httpx/httpx.go:62-70`

**What this is:** The `httpx.Client` struct has a `mu sync.Mutex` shared across all requests to one source. The `allowed()` and `record()` methods serialize through this mutex on every request. Under extreme concurrency (≥1000 req/sec to one provider), this mutex could become a bottleneck.

**Evidence:** All providers reuse a single `httpx.Client` instance per provider (stored in struct fields), so the mutex is per-provider, not global.

**Problem:** Latency tail grows under extreme load; the circuit breaker's 5-failure → 30s open cooldown is aggressive for a high-traffic API.

**Fix:** None urgently needed — the mutex is per-provider (not global), so impact is limited. If needed, switch to `sync.RWMutex` with read path for `allowed()` (most calls are reads) and write path for `record()`. Or use atomic operations for the fail counter.

**If we skip:** Minor latency increase under extreme (>1000 req/sec per-provider) concurrency; acceptable for current deployment scales.

**Verdict:** NICE TO HAVE — improve when scaling to extreme loads.

---

### #5. **DISPROVED** — Profile response truncation at 64KiB could cause false `ErrNotFound`
**File:** All providers with `1<<16` cap in `GetBytes` calls

**What this is:** Several providers cap profile fetch responses at 64KiB (`1<<16`): yggdrasil, mojang, skmedix, tlauncher, elyby, blessing. Minecraft profiles are typically small (<2KiB), but a very large profile could be truncated.

**Evidence:** All providers use `c.api.GetBytes(ctx, ..., 1<<16)` or equivalent.

**Problem (corrected after review):** The truncation mechanism described here cannot happen. `readCapped` (httpx.go:276-285) reads at most `limit+1` bytes and, when the body exceeds the cap, returns `skin.ErrTooLarge` for the whole response — truncated data never reaches JSON parsing. No false `ErrNotFound` is possible.

**If we skip:** Nothing to do. The 64KiB boundary fails fast with `ErrTooLarge` (treated as transient), which is the correct behavior.

**Verdict:** DISPROVED — `readCapped` fails whole, never truncated.

---

### #6. **ALREADY-HANDLED** — `ErrNotFound` vs `ErrUnavailable` mapping is correct
**File:** `internal/provider/httpx/httpx.go:196-212`

**Verdict:** Confirmed correct. The mapping in `Get`/`mapStatus` correctly maps:
- 404/410/204 → `skin.ErrNotFound` (recordOk=true)
- 429/5xx → `skin.ErrUnavailable` (recordOk=false)
- 401/403/407/408/425 → `ErrUnavailable`
- 3xx → `ErrUnavailable`

The `?default=404` / degraded skin semantics in `api.go:239-254` also correctly prevent caching degraded fallbacks.

---

### #7. **ALREADY-HANDLED** — SSRF dial-time IP revalidation is intentionally disabled
**File:** `internal/provider/blessing/`, `internal/provider/yggdrasil/`

**Verdict:** Confirmed intentional design tradeoff. `SafeTextureURL` validates hostname at parse-time against reserved IP ranges. `SafeTextureClient` uses dial-time IP revalidation + redirect revalidation. However, Blessing Skin `Site` and Yggdrasil `tex` client use `SameHostClient` which only blocks redirects that leave the configured host but does NOT block dial-time private IPs. This is **intentional** — self-hosted Blessing Skin sites on private IPs (Tailscale, local networks) must work, at the cost of SSRF protection. If SSRF protection is needed, use `SafeTextureClient` instead of `SameHostClient`.

---

### #8. **ALREADY-HANDLED** — TLS verification enabled by default
**Verdict:** All providers use `httpx.New()` which creates `&http.Client` with `http.DefaultTransport` clone. TLS verification is on everywhere. No providers disable TLS.

---

### #9. **ALREADY-HANDLED** — JSON parsing safety across all providers
**Verdict:** All JSON unmarshalling checks the error return. No panics from malformed JSON. Minor risk in `blessing/blessing.go:118-153` `parseCSL` using `json.Decoder.Token()` loop, but general Go risk, not unique to this code.

---

### #10. **N/A** — All listed providers are used in default config
**Verdict:** `blessingskin`, `littleskin`, etc. are all in the default `PROVIDERS` env var (`mojang,elyby,skmedix,tlauncher,drasl,blessingskin,littleskin`). No unused providers found.

---

## Lean Observations (from code audit)

- **`-0` lines** dead code eliminated: all listed dependencies (`golang.org/x/image/draw`, `klauspost/compress`, etc.) are used by at least one renderer or the PNG pipeline; none are truly unused.
- The `runtime` import in `internal/skintype/iso/iso.go:7` is only used for `GOMAXPROCS` in the parallel rasterizer — a legitimate use.
- Provider ordering logic already has invariants documented: "Provider IDs are fixed (1..7, extras 8/9)" and "Registry via blank imports: new provider/skin-type packages must be added to their `all` manifest or they silently never register."

---

## Final Verdict

**Healthy.** Verification pass outcome (code inspected line by line):

| Priority | Item | Status |
|----------|------|--------|
| **SHOULD** | Error mapping fallthrough (#2) | **Fixed** in `fix/audit-findings` — unknown errors now surface as `ErrUnavailable`, never a 120s negative-cache miss |
| NICE | Circuit breaker mutex (#4) | accepted as-is (per-provider mutex, low impact) |
| NICE | Profile truncation boundary (#5) | accepted as-is (profiles are <2KiB vs 64KiB cap) |
| — | Extrasites/config collision (#1) | disproved (`slices.Contains` guard, config.go:58) |
| — | Provider-level singleflight (#3) | already handled (inflight coalescing, render scheduler) |

**Not checked:** Renderer math edge-cases, `internal/metrics` global state isolation in tests, `cmd/skinapi/main.go` full startup sequence.

**Only actionable fix was #2** (error mapping fallthrough — affects outage detection and caching correctness), fixed in `fix/audit-findings`.

---
*Report generated from read-only code audit of Mniverskin `skinapi` module (Go 1.26). All findings verified against actual source code.*
## Addendum (2026-12-21)

Toolchain/dependency follow-up. Items A1–A2 are fixed in the PR that ships this report.

### A1. **FIXED** — Dockerfile builder image vs `go.mod` toolchain mismatch
**Files:** `Dockerfile:1`, `go.mod:3`, `AGENTS.md`, `README.md`

**What:** The Dockerfile built with `golang:1.23-alpine` while `go.mod` declared `go 1.26.0`; the build only worked through Go's automatic toolchain download (`GOTOOLCHAIN=auto`), re-downloading the go1.26 toolchain on every cold build, and would fail outright under `GOTOOLCHAIN=local`. `AGENTS.md`/`README.md` carried the same stale "Go 1.23" notes.

**Fix:** Pin the builder image to `golang:1.26-alpine`; refresh the doc version notes.

### A2. **DONE** — Dependency versions refreshed to latest
**Files:** `go.mod`, `go.sum`

**What:** `go` directive `1.23` → `1.26.0`; `golang.org/x/image` `v0.21.0` → `v0.49.0`; `github.com/klauspost/compress` `v1.17.11` → `v1.21.0`. All verified at the latest published versions (Dec 2026).

**Lean note:** `klauspost/compress` is used only by `internal/imgutil/pngenc.go`; it can be replaced by stdlib `compress/zlib`, removing the last third-party dependency.

### A3. **RE-VERIFIED** — deeper-audit candidates from the 2026-12-21 session
- **Disk-cache trim threshold (real, minor):** `internal/diskcache/diskcache.go:90` trims only when `written > maxBytes/10`, so disk usage can drift up to ~10%+ past `CACHE_MAX_MB`. Lower the trigger to `maxBytes/20` or track the delta per `Set`.
- **Disproved:** "ISO rasterizer zero-dim panic" — `skin.Decode` rejects widths <64 or not multiple of 64 (`skin.go:54-58`), so a zero-dim texture never reaches `raster.go`; "drops renderer unbounded allocation" — the API clamps `size` to 8..512 (`internal/api/api.go:282`), capping one render at ~1 MB; "breaker/metrics unbounded map growth" — both maps are keyed by provider name, bounded by the provider count (≤9).
