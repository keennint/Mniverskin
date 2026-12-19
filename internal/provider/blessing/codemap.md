# internal/provider/blessing/

## Responsibility

Shared client for Blessing Skin servers (Blessing Skin, LittleSkin, and configured extra sites): CustomSkinAPI name lookup with Yggdrasil fallback, UUID/texture-id/cape lookups.

## Design

- `Site{root, host, api, tex, ygg}`; `New(label, root)` validates an http(s) URL with host, strips trailing slash, creates two `httpx.Client`s (10s API, 15s textures with redirect host pinned via `httpx.SameHostClient`) and a `yggdrasil.Client` at `root + "/api/yggdrasil"`. Invalid root returns nil (disabled provider; all methods return `ErrNotFound`).
- `Fetch(ctx, player)`: tries CustomSkinAPI `GET {root}/csl/{escaped name}.json` (capped 64KiB), parses with `parseCSL`, downloads `{root}/csl/textures/{hash}`. If CSL says not found (including "too large" body), falls back to `ygg.Fetch` (handles case differences).
- `parseCSL`: reads `skins` object in stream order, accepts first `default`/`slim` entry with a hex hash; falls back to legacy `"skin"` field. Hashes must be hex (path-injection guard).
- `FetchUUID`/`FetchTextureID` delegate to Yggdrasil client.
- `FetchCape`: tries CSL `"cape"` hex hash → `{root}/csl/textures/{hash}` via `tex.Cape`; falls back to `ygg.FetchCape`.

## Flow

`provider → blessing.Site → httpx / yggdrasil → skin.Skin or cape PNG`.

## Integration

- Consumers: `internal/provider/blessingskin`, `littleskin`, `extrasites`.
- Depends on `internal/provider/httpx`, `internal/provider/yggdrasil`, `internal/skin`.
- Tests in `blessing_test.go` / `site_test.go`.
