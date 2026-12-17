# internal/provider/tlauncher/

## Responsibility

TLauncher skin and cape provider with strict SSRF protection for server-supplied texture URLs.

## Design

- `init()` registers `&TLauncher{profileBase: defaultProfileURL, api: httpx.New(..., 10s), tex: httpx.NewWithHTTP("TLauncher textures", safeTextureClient(15s))}` where `defaultProfileURL = "https://auth.tlauncher.org/skin/profile/texture/login/"`.
- `profile(ctx, player)`: rejects empty, `.`, `..`, or names containing `/`/`\`; GETs `profileBase + url.PathEscape(player)` (64KiB cap); non-JSON response → `ErrNotFound` (unknown names return an HTML page). JSON shape `SKIN{url,metadata.model}` / `CAPE{url}`.
- `safeTextureURL(raw)`: requires http(s) URL with host and no userinfo, rejects `localhost`, `*.localhost`, `*.local`, `*.internal`, and literal loopback/private/link-local/unspecified IPs; forces scheme to `https`.
- `safeTextureClient(timeout)`: custom `http.Client` with a `net.Dialer.Control` that rejects private/reserved resolved IPs at dial time (anti DNS rebinding), `CheckRedirect` rejecting redirects to unsafe URLs and capping at 3 redirects.
- Texture downloads go through the safe client (no shared transport) via `httpx.NewWithHTTP`.

## Flow

- `Name() = "tlauncher"`, `ID() = 3`.
- `Fetch`: `profile` → `safeTextureURL(SKIN.URL)` → `tex.Texture(..., model == "slim")`.
- `FetchCape`: `profile` → `safeTextureURL(CAPE.URL)` → `tex.Cape`.
- No UUID, texture-id, or name-filter support; only names.

## Integration

- Depends on `internal/provider/httpx`, `internal/provider`, `internal/skin`.
- Registered in `all`; default order includes `tlauncher`; priority digit 3. HD skins up to 1024x512 (see `skin.MaxDimension`).
- Tests in `tlauncher_test.go` (safe URL/client behavior).
