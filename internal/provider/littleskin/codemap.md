# internal/provider/littleskin/

## Responsibility

Skin provider for LittleSkin (`https://littleskin.cn`).

## Design

`init()` registers `&LittleSkin{c: blessing.New("LittleSkin", "https://littleskin.cn")}`. Thin wrapper delegating to `blessing.Site`.

## Flow

- `Name() = "littleskin"`, `ID() = 7`.
- Implements `Provider` (`Fetch`), `UUIDProvider` (`FetchUUID`), `CapeProvider` (`FetchCape`), `TextureIDProvider` (`FetchTextureID`): forward to `blessing.Site` (CSL + Yggdrasil fallback, skin library texture IDs).
- Serves HD skins (`128x128` up to `512x512`) via its texture downloads; also offline/Chinese names.

## Integration

- Depends on `internal/provider/blessing`, `internal/skin`.
- Registered in `internal/provider/all`; default `PROVIDERS` last entry; priority digit 7.
