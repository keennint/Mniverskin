# internal/skintype/testutil/

## Responsibility

Shared test helper for the skintype render packages (`testutil.go`). Test-only: imported exclusively by `*_test.go` files, never linked into the production binary.

## Design

- `HD(t, s, k)` upscales a skin k× with nearest neighbour, PNG-encodes it, and decodes it back through `skin.Decode` — the canonical way to build an HD (`K > 1`) fixture in tests.

## Integration

- Used by `internal/skintype/flat`, `internal/skintype/iso`, and `internal/skintype/styled` in their `TestHDMatchesVanilla` golden tests (HD render must match the vanilla render).
- Lives outside the codemap-excluded test rule because it is a regular package (a non-`_test` file), following the `internal/bench` test-only-by-design precedent.
