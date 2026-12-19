# internal/site/static/

## Responsibility

Source of the embedded docs, live tracer and playground page (`index.html`, `script.js`, `styles.css`, `favicon.svg`), plus the vendored third-party `skinview3d.bundle.js`.

## Design

- No build step and no dependencies; served verbatim (gzipped at runtime) by `internal/site/site.go`.
- `index.html` holds static prose and placeholders (`#type-grid`, `#route-list`, `#param-rows`, `#example-grid`, `#src-rows`, `#trace-form`, `#health-rows`, `#panel-play` form/preview, etc.) and three tab panels: docs, live ("How it works"), playground.
- `script.js` is an IIFE and the single source of truth for the API description: `TYPES`, `PARAMS`, `V3D`, `ROUTES`, `EXAMPLES`, `LAYERS`, `CAPE_TYPES`, type groups (`IMG`, `ISO`, `BODYLIKE`, `AAABLE`, `LAYERED`). It builds the docs tables, examples, playground controls and output snippets from those tables. `CAPE_TYPES` lists the types whose "Hide layers" group carries a cape toggle (the iso renders with a torso plus the 3d viewer); the 3d viewer's cape is a checkbox in that group, not a separate select.
- `styles.css` provides layout/themes; `favicon.svg` is the site icon. `skinview3d.bundle.js` is a vendored third-party bundle (MIT, skinview3d) used by the `/3d` viewer; it is not included in `.slim/codemap.json` hashes.

## Flow

- `loadHealth()` → `GET /providers` (source priority, capabilities, stats).
- `loadPhases()` → `GET /timings` (phase timings from `metrics.Phases()`).
- `startLive()` polls health/phases every 5s while the live tab is active (`stopLive()` clears it); `selectTab`/`routeFromHash` handle tabs and hash deep links (docs section anchors, `#live`, `#playground?t=...&u=...` restored by `loadFromHash`).
- `loadSources()` → `GET /providers` fills the source-compatibility table (priority, name, cape/uuid support, found ratio, latency).
- Trace form submit → `GET /trace/{player}` (optional `priority`), rendered as timeline (`drawTrace`) and per-type render timings (`drawRenders`).
- Playground state → `queryFor()` builds query strings (`@name.param` exceptions included), `buildUrl()` produces image/3D URLs, output snippets for share/URL/HTML/curl; thumbnails are lazy-loaded via `IntersectionObserver`.
- API base defaults to same origin; overridable via header input or `?api=https://host`, and persisted in `localStorage["skinapi-base"]`.
- CSP (`style-src 'self'`) means scripts must assign styles via `element.style`, never inline `style` attributes.

## Integration

- Served by `internal/site/site.go` and routed by `internal/api/api.go`; all fetched endpoints (`/providers`, `/timings`, `/trace`, images, `/3d`, `/skin`, `/cape`) live in `internal/api`.
- `script.js` parameter/type metadata must stay in sync with `internal/skintype` renderers and the README.
