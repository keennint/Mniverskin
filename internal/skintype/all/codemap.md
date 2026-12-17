# internal/skintype/all/

## Responsibility

Skin-type manifest package: blank-imports all renderer/page packages so their `init()` registrations run.

## Design

`all.go` blank-imports `flat`, `iso`, `raw`, `styled`, `viewer`.

## Flow

Imported for side effects by `cmd/skinapi/main.go`. Each package registers its types on `internal/skintype`'s registry before `main`; `api.New` and `skintype.Names()` then see every type.

## Integration

- Consumer: `cmd/skinapi/main.go`.
- Required edit point when adding a skin type (README "Adding a skin type").
