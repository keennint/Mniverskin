# internal/cache/

## Responsibility

Generic in-memory TTL + LRU cache with a per-entry cost budget and optional expiry grace period (`Cache[V]`).

## Design

- 8 shards (power of two) selected by FNV-1a hash; each shard has its own mutex, `map[string]*list.Element`, LRU `container/list` (front = least recently used), and `maxCost = max(1, maxCost/8)` (so one entry may cost at most maxCost/8).
- `New[V](maxCost, costOf)`; `costOf == nil` means cost 1 per entry.
- `Set(key, v, ttl)` replaces existing entries, rejects entries larger than a shard budget, and evicts from the LRU front until under budget.
- `Get(key)` returns only fresh entries and refreshes recency; expired entries within `grace` stay resident, past grace they are removed.
- `GetStale(key)` returns `(value, fresh, ok)`: fresh entries refresh recency, expired-within-grace entries are returned without recency update, past-grace entries are removed.
- `Expiry(key)` returns the expiry time without touching recency (used by prewarm).
- `SetGrace(d)` configures how long expired entries remain readable.

## Flow

Callers: `service` result cache (`256MB`, cost includes PNG + decoded pixels, grace 1h, used for SWR and prewarm); `api` render cache (`64MB`, cost `len(png)`, no grace, 5min TTL); `provider/mojang` username→UUID (`20000`, 10min) and UUID→profile (`20000`, 60s) caches.

## Integration

- Consumers: `internal/service`, `internal/api`, `internal/provider/mojang`.
- Package-local tests (`cache_test.go`): `Get`/`GetStale` across the fresh / expired-within-grace / past-grace boundaries. Also exercised through `internal/service` and `internal/api` tests. Concurrency safety via per-shard locks.
