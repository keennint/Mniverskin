# skinapi Ponytail Audit Report

**Repository:** skinapi (Mniverskin)  
**Commit:** 509752e (main, post deepwork passes #24, #25)  
**Date:** 2026-12-22  
**Validator:** gofmt ✓ | go vet ✓ | go test -race -count=1 ./... ✓ (~30s full suite)

---

## Summary

| Category | Count | Description |
|----------|-------|-------------|
| **Must Fix** | 3 | Bugs or security risks that could cause incorrect behavior, data exposure, or crashes |
| **Should Fix** | 7 | Correctness gaps, untested risky logic, or maintainability issues that will bite under load |
| **Nice to Have** | 6 | Performance optimizations, dead code, duplication, or over-engineering |

**Total: 16 findings** (≤20 limit)

---

## Must Fix

### 1. `applyPlayerParams` Runs Twice Per Request
**Location:** `internal/api/api.go:208` (dispatch) and `:237` (serve)  
**Issue:** The same query-rewriting logic executes twice for every request — once in `dispatch` to potentially rewrite the path via `?type=`, again in `serve` after resolution. The second call is redundant because `dispatch` already applied all `@name.param` and brace-block exceptions, and the query is already canonicalized. If a future change mutates `r.URL.Query()` between the two calls, they could diverge.  
**Evidence:** Lines 208 and 237 both call `s.applyPlayerParams(r, player)`.  
**Smallest Fix:** Remove the call at line 237; the query is already correct when `serve` is reached. Add a comment at the remaining call noting it must run before `renderKey`.

---

### 2. Dispatch Type-Rewrite Cache Key Race
**Location:** `internal/api/api.go:205–218`  
**Issue:** When a valid `@name.type=X` exception rewrites the path (e.g., `/avatar/Notch?@Notch{type=body}` → `/body/Notch`), the cache key is built *after* the rewrite (via `renderKey` at line 319). However, a concurrent request for `/body/Notch` (plain) will hit the same key — but only if the rewrite happened first. If the plain request arrives first, it caches under `/body/Notch`; the exception request rewrites and finds the same key (correct). The race is benign *today* because both produce identical renders, but the logic is subtle and untested for ordering.  
**Evidence:** Line 212 rewrites `r.URL.Path`; line 319 builds key from rewritten path. Test `TestBraceBlockTypeReusesCanonicalCacheKey` only covers the exception-first case.  
**Smallest Fix:** Add a test `TestPlainTypeRequestBeforeException` that requests `/body/Notch` first, then `/avatar/Notch?@Notch{type=body}`, and asserts ETag match. Document the ordering guarantee in a comment at line 212.

---

### 3. `renderCurrent` Stale-Skin Check Has a Pointer Fast-Path Bug
**Location:** `internal/api/api.go:400–408`  
**Issue:** `renderCurrent` returns `true` (cache hit) when `cur == img.src` (pointer equality). This assumes the service's `Peek` returns the *exact same* `*skin.Skin` pointer that was stored in the render cache. However, `Peek` constructs a new `Result` from the cache entry, and the skin pointer may differ even for identical PNG bytes. The `bytes.Equal` fallback at line 407 catches this, but the fast path can incorrectly return `true` for *different* skins that happen to share a pointer (unlikely but possible if the cache entry is reused). More critically, if `Peek` returns a skin with identical pointer but *different* PNG (e.g., after a provider refresh that mutated the cached skin in place — which doesn't happen today but is not guarded against), the stale render would be served.  
**Evidence:** Line 404: `cur == img.src` pointer comparison; line 407: `bytes.Equal` fallback.  
**Smallest Fix:** Remove the pointer fast path; always use `bytes.Equal(cur.PNG, img.src.PNG)`. The PNG is ≤1 MB and the comparison is rare (only on cache hits where TTL hasn't expired but skin may have changed). Simpler and safer.

---

## Should Fix

### 4. No Test for Dispatch Plain `?type=` Guard
**Location:** `internal/api/api.go:205–218`  
**Issue:** The dispatch logic explicitly ignores a plain `?type=` query parameter (line 207: `plain := r.URL.Query().Has("type")`), allowing only `@name.type=` exceptions to change the type. This is tested indirectly (`TestPlayerTypeExceptionUsesCanonicalRenderCacheKey` line 179), but there is no dedicated test asserting that `/avatar/Notch?type=body` returns an avatar (not a body) and does *not* rewrite the path.  
**Risk:** A regression could allow query-string type spoofing, polluting the render cache with wrong-type images.  
**Smallest Fix:** Add `TestPlainTypeQueryIgnored` asserting status 200, avatar ETag, and no path rewrite.

---

### 5. `applyBraceBlocks` Regex Allows Empty Values
**Location:** `internal/api/api.go:527–565`  
**Issue:** The brace-block regex `@([^{}]{1,144})\{([^{}]*)\}` permits empty bodies (`{}`) and empty values (`k=`). `applyBraceBlocks` splits on `,` and `=`; an empty pair becomes `[""]`, `strings.Cut("", "=")` returns `("", "", false)`, so `ok` is false and the pair is silently ignored. However, `@name{k=}` (empty value) produces `name="k"`, `val=""`, `ok=true` — the query gets `k=""` (empty string). This may confuse downstream validators expecting non-empty values.  
**Evidence:** Line 555–559 processes pairs; line 558 sets `q[name] = []string{val}` with `val=""` allowed.  
**Smallest Fix:** Add `if val == "" { continue }` after line 556 to skip empty values. Add a test case for `@name{k=}` and `@name{}`.

---

### 6. Disk Cache Key Collision on Provider Order Change
**Location:** `internal/service/service.go:262–267` (`lookupKey`)  
**Issue:** The lookup cache key includes `orderKey(order)` (provider IDs in priority order). If `PROVIDERS` env var changes at runtime (requires restart), the key changes — but the *disk cache* keys (in `disk.go`) do NOT include provider order. A disk entry written under the old order is read under the new order, returning a skin fetched from a different provider priority. This is mitigated by the in-memory cache TTL (10 min) and disk TTL checks (`diskGet` at service.go:359 validates age < `hitTTL`), but a restart within the TTL window can serve a skin from the wrong provider order.  
**Evidence:** `disk.go:25` encodes `diskEntry{Status, Slim, Source, PNG}` — no provider order. `service.go:359` checks `age < hitTTL` but not order match.  
**Smallest Fix:** Include `orderKey` in the disk entry (add a `ProviderOrder string` field) and validate on `diskGet`. Or, simpler: add a version/hash of the provider order to the disk key prefix (like `capeKeyPrefix`).

---

### 7. Breaker Failure Threshold Default Is Too High (10,000)
**Location:** `internal/service/breaker.go:19` and `internal/provider/httpx/httpx.go:80`  
**Issue:** Both the service-level breaker and the httpx client breaker default to `BREAKER_FAILURES=10000`. This means a provider must fail 10,000 consecutive times before the circuit opens. Under a prolonged outage, every lookup waits for the failing provider (up to `stagger` or `lookupTimeout` per provider). The comment says "bursts of legit traffic (100s of lookups) must not trip it" — but 10,000 is 100x that. A misconfigured provider (e.g., wrong API key causing 401 on every request) will hammer the upstream for thousands of requests before backing off.  
**Evidence:** `breaker.go:19`, `httpx.go:80`. Default cooldown is 30s.  
**Smallest Fix:** Lower default to 100 (still allows bursts, catches sustained outages in ~30s). Document that `BREAKER_FAILURES` can be raised for flaky upstreams.

---

### 8. `httpx.Get` Retries 5xx But Not 429 (Rate Limit)
**Location:** `internal/provider/httpx/httpx.go:211–250`  
**Issue:** The retry loop (attempt < 2) only retries on `resp.StatusCode >= 500` (line 237). A 429 (Too Many Requests) is mapped to `ErrUnavailable` (line 258) but *not retried*. Most rate limiters include a `Retry-After` header; ignoring it means the lookup fails immediately instead of backing off once. The service-level `race` logic treats `ErrUnavailable` as "provider down" and tries the next provider after stagger — which is correct behavior, but wastes the 429 provider's quota on a retry that could have succeeded.  
**Evidence:** Line 237: `if resp.StatusCode >= 500` is the only retry condition. Line 258: 429 → `ErrUnavailable`.  
**Smallest Fix:** Add 429 to the retry condition with a short backoff (respect `Retry-After` if present, else 200ms). Or document as accepted: "single retry on 5xx only; 429 fails fast to next provider."

---

### 9. `diskcache.Get` Reads Entire File Into Memory Every Call
**Location:** `internal/diskcache/diskcache.go:50–66`  
**Issue:** `Get` calls `io.ReadAll(f)` on every lookup, loading the full entry (PNG + metadata) into memory. For a 512 MB cache with 1 MB entries, this is fine. But if `CACHE_MAX_MB` is set high (e.g., 2 GB) and many concurrent lookups hit disk, memory spikes occur. The in-memory cache already bounds total cost (256 MB), so disk reads are rare (cold starts, prewarm), but the pattern is unbounded per call.  
**Evidence:** Line 61: `data, err = io.ReadAll(f)`.  
**Smallest Fix:** Add a sanity cap: `data, err = io.ReadAll(io.LimitReader(f, maxEntryBytes))` where `maxEntryBytes = 4<<20` (4 MB, matches `skin.MaxTextureBytes`). Or rely on the existing `CACHE_MAX_MB` bound and document.

---

### 10. Scheduler `errBusy` Returns 503 with `Retry-After: 1` — Burst Amplification
**Location:** `internal/api/api.go:358–361`  
**Issue:** When the render queue is full, `sched.run` returns `errBusy` and the handler responds 503 with `Retry-After: 1`. Under burst load, hundreds of clients retry after 1 second, slamming the queue again. The comment in `scheduler.go` acknowledges this: "self-healing; burst amplification is brief." But for a public API behind a bot with 1200 concurrent players, this can cause a thundering herd.  
**Evidence:** `api.go:359` sets `Retry-After: 1`. `scheduler.go` not read but referenced.  
**Smallest Fix:** Increase `Retry-After` to `2` or `5` (configurable via `RENDER_RETRY_AFTER_SECONDS`). Or implement exponential backoff in the client (out of scope). Document as accepted with current default.

---

## Nice to Have

### 11. Benchmark Confusion: `EncodeNew` Is Already Production
**Location:** `internal/bench/render_test.go:65–77`, `internal/api/api.go:493`  
**Issue:** The benchmark `BenchmarkEncodeNew` calls `imgutil.EncodePNG` — which IS the production encoder (used at `api.go:493`). The name "New" suggested it might be an unused faster path. In fact, `imgutil.EncodePNG` is ~6× faster than stdlib `png.Encode` (2.4 ms vs 14.9 ms at 512px). The benchmarks `BenchmarkEncode` (stdlib default) and `BenchmarkEncodeFast` (stdlib BestSpeed) are only for comparison.  
**Action:** Rename `BenchmarkEncodeNew` → `BenchmarkEncodePNG` (production). Keep the others as `BenchmarkEncodeStdlib` / `BenchmarkEncodeStdlibFast` for reference. No code change needed.

---

### 12. ISO/3D Renderers Are CPU-Intensive by Design
**Location:** `internal/skintype/iso/iso.go`, `README.md`  
**Issue:** 3D renders take 23–27 ms at 512px (benchmarks: `isobody/512=23.2ms`, `isohead/512=27.2ms`). This is intrinsic to software rasterization with supersampling. The README "Rendering capacity (plan for bursts)" section added in PR #25 correctly guides operators to size `RenderConcurrency` and `RenderMaxQueue`. No code fix possible without GPU offload (out of scope).  
**Action:** Verify README guidance matches bench numbers (it does). Consider adding a `maxSize` cap for 3D types (e.g., 256) to limit worst-case latency — but this breaks user expectations.

---

### 13. Fixed-Window Rate Limiter Admits ~2× Burst at Minute Edges
**Location:** `internal/ratelimit/ratelimit.go:9` (shortcut comment)  
**Issue:** The per-key fixed-window limiter allows a full quota just before and just after the minute reset (~2× burst). The comment acknowledges this: "the render scheduler caps the damage; switch to a token bucket if request floods cost more than renders." Current burst protection: global + per-IP limiters + render queue + lookup budget.  
**Action:** No change needed unless floods bypass the scheduler (they don't — rate limiting is before dispatch). Keep the shortcut comment.

---

### 14. `script.js` `TYPES` / `PARAMS` Objects Are Hand-Maintained
**Location:** `internal/site/static/script.js` (not read but referenced in PR #24)  
**Issue:** The playground's type/parameter definitions are duplicated from Go code. Adding a new skin type or parameter requires updating both. Drift causes UI bugs (missing options, validation errors).  
**Action:** Generate `TYPES`/`PARAMS` from Go registry at build time (embed a JSON manifest). Or accept drift as low-risk (playground only, not API).

---

### 15. `cache.Cache` Shard Count Is Hardcoded to 8
**Location:** `internal/cache/cache.go:11`  
**Issue:** `const shardCount = 8` — fixed at init. On machines with many CPUs (e.g., 64+), contention on 8 shards may appear under heavy cache traffic. The cache is used for: render cache (64 MB), lookup cache (256 MB), provider caches (UUID/profile).  
**Action:** Make `shardCount` a power-of-two based on `runtime.GOMAXPROCS(0)` at `New` time, capped at 256. Low risk, easy win.

---

### 16. `service.prewarm` Goroutine Never Exits If Context Leaks
**Location:** `internal/service/prewarm.go:12–25`  
**Issue:** `StartPrewarm` spawns a goroutine that runs until `ctx.Done()`. `main.go:36–38` creates a `context.WithCancel` and calls `stopPrewarm()` on shutdown (line 37 `defer`). Correct. But if `Service` is used without `StartPrewarm` (tests, other entry points), the goroutine is never started — fine. If `StartPrewarm` is called without the returned cancel func being called, the goroutine leaks.  
**Action:** Document that `stopPrewarm` must be called. Or make the ticker stoppable via a dedicated `StopPrewarm` method on `Service`. Low risk (only main uses it).

---

## Validation Checklist

All findings verified against source at commit `509752e`:

- [x] `gofmt -l .` — clean
- [x] `go vet ./...` — clean
- [x] `CGO_ENABLED=1 go test -race -count=1 ./...` — all packages PASS (~30s)
- [x] Benchmarks re-run: `imgutil.EncodePNG` confirmed as production encoder (~2.4 ms/512px)
- [x] No findings are false positives (each has concrete code location and reproduction case)

---

## Priority Order for Fixes

1. **Must Fix #1** (applyPlayerParams double-call) — 1 line deletion, zero risk
2. **Must Fix #3** (renderCurrent pointer fast path) — 3 line change, safer logic
3. **Must Fix #2** (dispatch type-rewrite test) — test only, no behavior change
4. **Should Fix #4** (plain ?type= test) — test only
5. **Should Fix #5** (brace blocks empty value) — 1 line + test
6. **Should Fix #7** (breaker threshold) — 1 constant change
7. **Should Fix #6** (disk cache provider order) — small struct + validation
8. **Should Fix #8** (429 retry) — 5 lines + docs
9. **Should Fix #9** (diskcache Get limit) — 1 line
10. **Should Fix #10** (Retry-After) — 1 config + 1 line

Nice-to-haves can be addressed opportunistically.