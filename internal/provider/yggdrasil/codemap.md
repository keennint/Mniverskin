# internal/provider/yggdrasil/

## Responsibility

Shared client for authlib-injector/Yggdrasil-style skin servers (Drasl, Blessing Skin, LittleSkin): name→profile ID, session profile textures, cape, and skin-library texture IDs.

## Design

- `Client{apiRoot, origin, host, api, tex}`; `New(label, apiRoot)` validates root URL, trims trailing slash, derives `origin = scheme://host` and allowed texture `host`; uses `httpx.SameHostClient` for texture downloads to prevent redirects leaving the host; returns nil for invalid root (disabled).
- All requests use `httpx.Client`; nil receivers return `ErrNotFound`.
- `Fetch(ctx, player)`: `profileID` POSTs `{apiRoot}/api/profiles/minecraft` with JSON `[player]` (via `api.Do`, 64KiB cap), parses list of `{id,name}`, matches case-insensitively, then `FetchUUID`.
- `FetchUUID(ctx, id)`: GET `{apiRoot}/sessionserver/session/minecraft/profile/{escaped id}`, decodes `properties[name="textures"]` base64 JSON; requires `SKIN` URL to pass `sameHost` (same host as API root, http/https) before downloading via `tex.Texture(..., model == "slim")`.
- `FetchCape(ctx, player)`: name → profileID → textures → `sameHost(CAPE.URL)` → `tex.Cape`.
- `FetchTextureID(ctx, tid)`: GET `{origin}/skinlib/info/{escaped tid}` with `Accept: application/json` and `X-Requested-With: XMLHttpRequest`; requires non-empty `hash`, `public` not false/0, `type` in `steve`/`alex`, lowercase hex hash; downloads `{origin}/textures/{hash}` via `tex.Texture(..., type == "alex")`. Capes/private textures yield `ErrNotFound`.

## Flow

`provider (drasl / blessing) → yggdrasil.Client → httpx → skin.Skin | cape bytes`.

## Integration

- Consumers: `internal/provider/drasl`, `internal/provider/blessing` (and transitively `blessingskin`, `littleskin`, `extrasites`).
- Depends on `internal/provider/httpx`, `internal/skin`.
