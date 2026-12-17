# internal/metrics/

## Responsibility

Dependency-free metrics registry and Prometheus exposition (`metrics.go`) plus request-phase timing histograms (`phases.go`).

## Design

- Global mutex-protected state: per-provider `provStats` and named `counts` counters (`Inc`).
- `Observe(name, outcome, duration, err)` records found/notFound/failed counts, total duration, last OK/error timestamps + error text, and an EWMA latency (`ewma += (d-ewma)/8`) only for calls that got an answer (`Found`/`NotFound`).
- `Latency(name)` exposes that EWMA; `service.wait` uses it for adaptive provider stagger.
- `Providers()` returns sorted snapshots (`Provider` JSON used by `/providers`).
- `ObservePhase(name, d)` stores count/total/max and a 512-sample ring buffer; `Phases()` computes avg, p95 over retained samples and max, sorted slowest-first (consumed by `/timings` and `script.js` live tab).
- `Write(io.Writer)` emits Prometheus text:
  - `skinapi_provider_requests_total{provider,result="found|not_found|error"}`
  - `skinapi_provider_latency_milliseconds_avg{provider}`
  - `skinapi_phase_milliseconds{phase,stat="avg|p95"}`
  - `skinapi_<counter_name>` for each `Inc` counter.
- `Reset()` clears all state (test isolation).

## Flow

Service query races call `Observe` per provider; service cache paths increment counters (`cache_hits_total`, `stale_while_revalidate_total`, `disk_cache_hits_total`, `lookups_total`, `stale_served_total`, `prewarm_refreshes_total`). API `serveImage`/cache paths call `ObservePhase`; `/metrics` calls `Write`; `/providers` calls `Providers`; `/timings` calls `Phases`.

## Integration

- Producers: `internal/service/query.go`, `service.go`, `prewarm.go`, `internal/api/api.go`, `internal/api/extra.go`.
- Consumers: `internal/api` (`providersStatus`, `metricsText`, `/timings`, metrics phases), `internal/service` (`wait` via `Latency`), `internal/site/static/script.js` (display).
