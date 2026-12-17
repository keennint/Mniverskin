# internal/provider/drasl/

## Responsibility

Drasl (self-hostable authlib-injector/Yggdrasil server) skin provider.

## Design

`init()` registers `&Drasl{c: yggdrasil.New("Drasl", draslRoot())}`. `draslRoot()` reads `DRASL_URL` env var: unset/empty → `https://drasl.unmojang.org`; `"off"` → empty string (which makes `yggdrasil.New` return nil, disabling the provider); otherwise trimmed base URL. Appends `"/authlib-injector"` as the Yggdrasil API root.

## Flow

- `Name() = "drasl"`, `ID() = 5`.
- Implements `Provider` (`Fetch`), `UUIDProvider` (`FetchUUID`), `CapeProvider` (`FetchCape`) by delegating to `yggdrasil.Client` (name → POST `/api/profiles/minecraft`, UUID → session profile, cape from profile).
- No texture-id support, no name filter.

## Integration

- Depends on `internal/provider/yggdrasil`, `internal/skin`.
- Registered in `all`; default provider order places `drasl` fifth; configured via `DRASL_URL` (`README.md`, `docker-compose.yml`).
