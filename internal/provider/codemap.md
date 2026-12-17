# internal/provider/

## Responsibility

Pluggable skin-source contract, capability interfaces, and global registry. Concrete provider packages live in subfolders.

## Design

- `Provider`: `Name() string` (config key), `ID() int` (priority digit for `?priority=`), `Fetch(ctx, player) (*skin.Skin, error)`. Errors must be `skin.ErrNotFound` for unknown player or `skin.ErrUnavailable` (wrapped ok) for down/rate-limited sources.
- Optional capability interfaces checked via type assertion in `service`:
  - `NameFilter` — `AcceptsName(player) bool` skips impossible names without network; rejecting a name also enables fan-out mode in `service.race`.
  - `UUIDProvider` — `FetchUUID(ctx, id)` for 32-hex lowercase UUIDs.
  - `CapeProvider` — `FetchCape(ctx, player) ([]byte, error)`.
  - `TextureIDProvider` — `FetchTextureID(ctx, tid)` for `tid:123` lookups.
- Helpers: `ParseUUID` (accepts dashed/undashed, returns 32 lowercase hex), `ParseTextureID` (parses `tid:<digits>`, trims leading zeros, length 5–14).
- Registry: mutex-guarded `map[string]Provider`; `Register(p)` called from package `init()`; `Get(name)`; `All()` sorted by `ID()`.

## Flow

Providers register themselves at process start through `internal/provider/all` blank imports. `service.New(cfg.Providers)` resolves the ordered list via `Get`; `service.Order` reorders by `ID()` digits; `service.query/queryCape` type-assert capabilities and call `Fetch*`; `api.providersStatus` reports capabilities (`CapeProvider`, `UUIDProvider`) and flags.

## Integration

- Consumers: `internal/service`, `internal/api`, `internal/provider/all`, `cmd/skinapi/main.go`.
- Subpackages (each has its own `codemap.md`): `all`, `httpx`, `blessing`, `yggdrasil`, `mojang`, `elyby`, `tlauncher`, `skmedix`, `drasl`, `blessingskin`, `littleskin`, `extrasites`.
- Adding a provider: new package implementing `Provider`, call `provider.Register` in `init()`, add blank import to `all/all.go` (and env-config if needed).
