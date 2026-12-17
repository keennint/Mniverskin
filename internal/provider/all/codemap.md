# internal/provider/all/

## Responsibility

Provider manifest package: blank-imports every concrete provider package so their `init()` functions register them.

## Design

Single file `all.go` with blank imports of `blessingskin`, `drasl`, `elyby`, `extrasites`, `littleskin`, `mojang`, `skmedix`, `tlauncher`. Helper packages (`httpx`, `blessing`, `yggdrasil`) are imported transitively by those providers.

## Flow

`cmd/skinapi/main.go` imports `_ "skinapi/internal/provider/all"`. Go runs all imported packages' `init()` before `main`; each provider calls `provider.Register`. Since `service.New(cfg.Providers)` runs in `main` after initialization, all names are available.

## Integration

- Consumer: `cmd/skinapi/main.go`.
- Required edit point when adding a provider (see README "Adding a provider").
