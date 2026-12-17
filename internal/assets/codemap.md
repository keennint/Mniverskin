# internal/assets/

## Responsibility

Embeds the bundled default fallback skin (`steve.png`) into the binary.

## Design

`//go:embed steve.png` into exported `var Steve []byte`. Avoids any network dependency for the default-skin fallback.

## Flow

`service.New` calls `skin.Decode(assets.Steve, false)` and stores the result as `Service.steve`; `api.resolve` serves it for unknown players (unless `?default=404`) or when all providers are unavailable (marked degraded).

## Integration

- Producer: `assets.Steve`.
- Consumer: `internal/service` (`New`, `Default`).
- Tested indirectly by skin/service tests.
