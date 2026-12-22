// Package cache is a small in-memory TTL cache with a total cost budget and LRU eviction.
// Keys are spread over independent shards so concurrent lookups rarely contend on one lock.
package cache

import (
	"container/list"
	"runtime"
	"sync"
	"time"
)

// shardCount returns a power-of-two shard count based on GOMAXPROCS, capped at 256.
func shardCount() int {
	n := runtime.GOMAXPROCS(0)
	if n < 8 {
		n = 8
	}
	// round up to next power of two
	n--
	n |= n >> 1
	n |= n >> 2
	n |= n >> 4
	n |= n >> 8
	n |= n >> 16
	n++
	if n > 256 {
		n = 256
	}
	return n
}

type entry[V any] struct {
	key  string
	val  V
	exp  time.Time
	cost int64
}

type shard[V any] struct {
	mu      sync.Mutex
	items   map[string]*list.Element
	order   *list.List // front = least recently used
	cost    int64
	maxCost int64
}

type Cache[V any] struct {
	shards []shard[V]
	costOf func(V) int64
	grace  time.Duration // how long an expired entry stays readable through GetStale
}

// SetGrace keeps expired entries for d so GetStale can still return them. Get never does.
func (c *Cache[V]) SetGrace(d time.Duration) { c.grace = d }

// New creates a cache holding at most maxCost in total (split evenly across shards, so a
// single entry may cost at most maxCost/shardCount). costOf nil means every entry costs 1.
func New[V any](maxCost int64, costOf func(V) int64) *Cache[V] {
	if costOf == nil {
		costOf = func(V) int64 { return 1 }
	}
	n := shardCount()
	c := &Cache[V]{shards: make([]shard[V], n), costOf: costOf}
	for i := range c.shards {
		c.shards[i] = shard[V]{items: map[string]*list.Element{}, order: list.New(), maxCost: max(1, maxCost/int64(n))}
	}
	return c
}

func (c *Cache[V]) shardFor(key string) *shard[V] {
	h := uint32(2166136261) // FNV-1a
	for i := 0; i < len(key); i++ {
		h = (h ^ uint32(key[i])) * 16777619
	}
	return &c.shards[h&uint32(len(c.shards)-1)]
}

func (c *Cache[V]) Get(key string) (V, bool) {
	v, fresh, _ := c.GetStale(key)
	if !fresh {
		var zero V
		return zero, false
	}
	return v, true
}

// Expiry reports when key stops being fresh, without touching its recency.
func (c *Cache[V]) Expiry(key string) (time.Time, bool) {
	s := c.shardFor(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	if el, ok := s.items[key]; ok {
		return el.Value.(*entry[V]).exp, true
	}
	return time.Time{}, false
}

// GetStale is Get that also returns entries expired less than the grace period ago;
// fresh tells which kind it found. Entries past the grace period are removed.
func (c *Cache[V]) GetStale(key string) (v V, fresh, ok bool) {
	s := c.shardFor(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	el, found := s.items[key]
	if !found {
		return v, false, false
	}
	e := el.Value.(*entry[V])
	now := time.Now()
	if now.Before(e.exp) {
		s.order.MoveToBack(el)
		return e.val, true, true
	}
	if now.Before(e.exp.Add(c.grace)) {
		return e.val, false, true
	}
	s.remove(el)
	return v, false, false
}

func (c *Cache[V]) Set(key string, v V, ttl time.Duration) {
	s := c.shardFor(key)
	cost := c.costOf(v)
	if cost > s.maxCost {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if el, ok := s.items[key]; ok {
		s.remove(el)
	}
	s.items[key] = s.order.PushBack(&entry[V]{key, v, time.Now().Add(ttl), cost})
	s.cost += cost
	for s.cost > s.maxCost {
		s.remove(s.order.Front())
	}
}

func (s *shard[V]) remove(el *list.Element) {
	e := s.order.Remove(el).(*entry[V])
	delete(s.items, e.key)
	s.cost -= e.cost
}
