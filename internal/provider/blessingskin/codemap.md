# internal/provider/blessingskin/

## Responsibility

Skin provider for the public Blessing Skin server `https://skin.prinzeugen.net`.

## Design

`init()` registers `&BlessingSkin{c: blessing.New("Blessing Skin", "https://skin.prinzeugen.net")}`. Thin wrapper delegating to `blessing.Site`.

## Flow

- `Name() = "blessingskin"`, `ID() = 6`.
- Implements `Provider` (`Fetch`), `UUIDProvider` (`FetchUUID`), `CapeProvider` (`FetchCape`), `TextureIDProvider` (`FetchTextureID`): all calls forward to `blessing.Site`.
- Name resolution uses CSL `/csl/{name}.json` then Yggdrasil; skips name filter (serves non-Java names).

## Integration

- Depends on `internal/provider/blessing` and `internal/skin`.
- Registered via blank import in `internal/provider/all`; default order includes `blessingskin` (position 6 in default `PROVIDERS`).
