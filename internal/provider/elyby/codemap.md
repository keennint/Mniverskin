# internal/provider/elyby/

## Responsibility

Ely.by skin and cape provider (name-based lookups only).

## Design

- `init()` registers `&ElyBy{api: httpx.New("Ely.by", 10s, ""), tex: httpx.New("Ely.by textures", 15s, "")}`.
- `textures(ctx, player)` GETs `http://skinsystem.ely.by/textures/{url.PathEscape(player)}` (capped 64KiB) and decodes JSON with `SKIN{url, metadata.model}` and `CAPE{url}`. Empty/non-JSON → `ErrNotFound`.

## Flow

- `Name() = "elyby"`, `ID() = 2`.
- `Fetch`: calls `textures`, requires `SKIN.URL`, downloads via `tex.Texture(..., model == "slim")`.
- `FetchCape`: requires `CAPE.URL`, downloads via `tex.Cape`.
- Does **not** implement `UUIDProvider`, `TextureIDProvider`, or `NameFilter`: UUID lookups are skipped by `service` (`errSkip`), and any name is attempted.

## Integration

- Depends on `internal/provider/httpx`, `internal/skin`.
- Registered in `all`; default order second; priority digit 2.
