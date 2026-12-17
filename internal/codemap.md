# internal/

## Responsibility

All application packages of the `skinapi` module. Nothing under `internal/` is importable outside the module.

## Design

Layered, registry-driven architecture:

- HTTP boundary: `api/` (routing, validation, caching of rendered images, scheduler, rate limiting, tracing endpoint).
- Domain pipeline: `service/` (provider racing, singleflight, TTL/SWR cache, circuit breaker, disk persistence, prewarm, trace).
- Pluggable extensions: `provider/` (skin sources) and `skintype/` (renderers/pages), each with a registry and an `all/` blank-import manifest.
- Shared types/infrastructure: `skin/`, `imgutil/`, `cache/`, `diskcache/`, `config/`, `assets/`, `site/`, `metrics/`, `ratelimit/`.

## Flow

`request → api.dispatch → skintype.Renderer/Page → api.resolve → service.Lookup → service.race → provider.Fetch* → skin.Skin`
and back: `skin.Skin → skintype renderer (imgutil) → PNG → api render cache + scheduler → HTTP response`.

## Integration

Each application package has its own `codemap.md`, except `internal/bench/`, which contains only tests/benchmarks and is intentionally excluded from codemap tracking. See also root `codemap.md` for the cross-package connection table.
