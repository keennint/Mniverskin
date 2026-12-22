# internal/provider/extrasites/

## Responsibility

Registers up to two additional Blessing Skin servers supplied via the `EXTRA_BLESSING_SITES` environment variable.

## Design

- `init()` splits `EXTRA_BLESSING_SITES` on commas, trims, skips empties, takes at most two; for each, builds `blessing.New("Extra "+url, url)` (invalid roots are skipped) and registers `&Site{name: "extra1"|"extra2", id: 8|9, c: ...}`.
- `Site` exposes `Name()`, `ID()`, and delegates `Fetch`, `FetchUUID`, `FetchTextureID`, `FetchCape` to `blessing.Site`.

## Flow

At process start, valid configured servers become providers `extra1` (ID 8) and `extra2` (ID 9). `config.Load()` counts entries that pass the same http/https-with-host validation as `blessing.New` and appends those names to `Providers` as last fallbacks if not already listed.

## Integration

- Depends on `internal/provider/blessing`, `internal/provider`, `internal/config` (name contract `extra1`/`extra2`).
- Registered in `internal/provider/all`; documented in README configuration and `docker-compose.yml`.
