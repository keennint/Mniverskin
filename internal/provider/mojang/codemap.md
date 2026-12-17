# internal/provider/mojang/

## Responsibility

Official Mojang skin/cape provider: username → UUID → session profile (signed base64 textures) → texture download.

## Design

- `Mojang` holds two `httpx.Client`s (`api` 10s, `tex` 15s), an `ids` `cache.Cache[string]` (20000 entries, 10min TTL, lowercase username → UUID), a `prof` `cache.Cache[profile]` (20000 entries, 60s TTL, UUID → skin/cape texture metadata), and `flights` singleflight.
- `flight.go`: `flights.do(ctx, key, fn)` shares one in-flight call per key; the work runs on a context without the first caller's cancel (`context.WithoutCancel`), ref-counts waiters, cancels the operation when all waiters give up, and removes the entry so new callers start fresh. Shared by `lookupID` (`n:<name>`) and `textures` (`p:<uuid>`) so concurrent skin and cape lookups share a session request.
- `lookupID`: cached GET `https://api.mojang.com/users/profiles/minecraft/{name}` (64KiB cap), JSON `{id}`, stores UUID in `ids`.
- `textures` / `fetchTextures`: GET `https://sessionserver.mojang.com/session/minecraft/profile/{id}` (64KiB cap), finds `textures` property, base64-decodes and parses `textures.SKIN`/`CAPE` (URL + metadata.model), caches in `prof`.
- `AcceptsName` (implements `NameFilter`): Java rules — length 1–16, `A-Z a-z 0-9 _`.

## Flow

- `Name() = "mojang"`, `ID() = 1`.
- `Fetch(name)`: `lookupID` → `FetchUUID`.
- `FetchUUID(id)`: `textures` → clips SKIN URL → `tex.Texture(..., model == "slim")`.
- `FetchCape(player)`: accepts name or UUID (via `provider.ParseUUID`), resolves `textures`, downloads CAPE via `tex.Cape`.
- No `FetchTextureID`.

## Integration

- Depends on `internal/provider/httpx`, `internal/cache`, `internal/provider` (`ParseUUID`), `internal/skin`.
- Registered in `all`; default first provider; priority digit 1. `NameFilter` rejection triggers `service.race` fan-out for non-Java names.
- Tests: `name_test.go`, `flight_test.go`.
