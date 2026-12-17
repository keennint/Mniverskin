# cmd/skinapi/

## Responsibility

Process entry point and dependency wiring for the skin API server (`package main`, `main.go`).

## Design

Composition root. Uses blank imports (`_ "skinapi/internal/provider/all"`, `_ "skinapi/internal/skintype/all"`) so every provider and skin-type package runs its `init()` and calls `provider.Register` / `skintype.Register` before `service.New` resolves names.

## Flow

1. `config.Load()` reads env vars into `config.Config`.
2. Configure `log/slog` (text vs JSON via `LOG_FORMAT`).
3. `service.New(cfg.Providers)` validates provider names and decodes the embedded Steve skin.
4. Apply service tuning: `SetStagger(PROVIDER_STAGGER_MS)`, `SetAdaptive(true)`, `SetMissTTL(MISS_TTL_SECONDS)`, `StartPrewarm(ctx, 15s)`.
5. If `CACHE_DIR` is set, `diskcache.Open(dir, CACHE_MAX_MB<<20)` → `svc.SetDisk(d)`; failures log a warning and disable disk cache.
6. Build `http.Server` with `api.New(cfg, svc)` and timeouts (ReadHeader 5s, Read 15s, Write 60s, Idle 120s, MaxHeaderBytes 16KiB).
7. Listen and serve; on SIGINT/SIGTERM `srv.Shutdown` with a 10s timeout (also cancels prewarm via `stopPrewarm`).

## Integration

- Imports: `internal/api`, `internal/config`, `internal/diskcache`, `internal/service`, plus blank `internal/provider/all` and `internal/skintype/all`.
- Downstream: `api.New` holds `*service.Service`; all HTTP traffic goes through the handler returned there.
- Exposed externally by `Dockerfile` (`ENTRYPOINT ["/skinapi"]`) and `docker-compose.yml`; `.github/workflows/run-task.yml` is CI tooling unrelated to runtime.
