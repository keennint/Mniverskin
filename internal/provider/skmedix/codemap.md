# internal/provider/skmedix/

## Responsibility

SKMedix (SKLauncher) skin provider, including offline-mode UUID resolution.

## Design

- `init()` registers `&SKMedix{api: httpx.New("SKMedix", 15s, "sklauncher/3.2"), tex: httpx.New("SKMedix textures", 15s, "")}`.
- `offlineUUID(name)`: Java `UUID.nameUUIDFromBytes("OfflinePlayer:"+name)` — MD5 with version 3 / variant bits, 32 hex chars.
- `FetchUUID(id)` GET `https://sessionserver.skmedix.pl/profile/secure/{id}.json` (64KiB cap), decodes JSON `properties[0].Value` base64 textures payload, extracts `textures.SKIN.URL` + metadata model. Rejects any texture URL whose host is not `textures.skmedix.pl` (host allowlist). Downloads via `tex.Texture`.

## Flow

- `Name() = "skmedix"`, `ID() = 4`.
- `Fetch(name)` computes `offlineUUID(name)` and calls `FetchUUID` (this is why offline-mode UUIDs resolve only here).
- Implements `UUIDProvider`; no cape support, no texture-id support, no name filter.

## Integration

- Depends on `internal/provider/httpx`, `internal/provider`, `internal/skin`.
- Registered in `all`; default order includes `skmedix`; priority digit 4. README notes offline UUIDs resolve only on SKMedix.
