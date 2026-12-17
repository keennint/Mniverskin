# internal/diskcache/

## Responsibility

Small persistent key/value file store for lookup results (`Store`), bounded by total bytes.

## Design

- One file per key: `dir/<sha256 first 2 hex>/<remaining hex>`.
- `Open(dir, maxBytes)` creates the dir, probes writability with a temporary `.probe` file, starts a background `trim()`. `maxBytes <= 0` means unlimited.
- `Get(key)` reads the file and returns bytes + file modification time (used as storage age in `service.diskGet`); any error is a miss.
- `Set(key, data)` writes to a temp file, renames atomically, and every `maxBytes/10` written bytes triggers async `trim()`.
- `trim()` walks all files, and when total size exceeds `maxBytes`, deletes oldest (by ModTime) until ≤ 90% of the budget.
- Write errors are returned and logged by the caller (`service.diskSet`); reads tolerate corruption/missing files.

## Flow

`cmd/skinapi/main.go` opens `Store` from `CACHE_DIR` + `CACHE_MAX_MB` and passes it to `service.SetDisk`; `service.diskGet`/`diskSet` encode/decode `diskEntry` binary blobs (`disk.go`).

## Integration

- Consumer: `internal/service` (`disk.go`); configured in `internal/config`.
- Atomic writes make concurrent readers safe; no in-process index (directory is source of truth).
