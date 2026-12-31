// Package cache implements the phase-8 cache-aside strategy: an in-process
// map with a manual TTL and lazy expiration. There is no background
// goroutine and no eviction sweep: an entry is checked when it is read and
// dropped on the spot when it is overdue.
//
// The pattern is the classic cache-aside one, owned by the service:
//
//   - Read: Get first; on a miss the repository hits the database and Set
//     fills the entry for the next caller.
//   - Write: after a successful Create/Update/Delete the service clears the
//     affected catalogs, so the next read misses and repopulates from the
//     database instead of serving a stale value until the TTL expires.
//
// Invalidation is catalog-wide (not per key): a write changes rows the
// cached lists may contain, and the set of affected list keys (every
// filter combination) is unknowable. Dropping the whole catalog is correct
// and cheap at this scale.
//
// Every drop goes through Invalidate, which counts it in
// cache_invalidations_total and logs it, so one can tell a miss (a key
// nobody wrote yet) from an invalidation (a key a write just made stale).
package cache

import (
	"log/slog"
	"os"
	"sync"
	"time"

	"offline-first/internal/platform/metrics"
)

// defaultTTL is used when CACHE_TTL is unset or invalid.
const defaultTTL = 30 * time.Second

// entry is one cached value plus the instant it stops being fresh.
type entry[V any] struct {
	value     V
	expiresAt time.Time
}

// Cache is a typed cache-aside store for a single catalog ("unit",
// "recipe"...). The catalog name labels the hit/miss metrics, so each
// dashboard row maps to one service.
type Cache[V any] struct {
	catalog string
	ttl     time.Duration

	mu      sync.RWMutex
	entries map[string]entry[V]
}

// New creates the cache for a catalog and registers it so other services
// can invalidate it (see Invalidate). ttl <= 0 falls back to DefaultTTL.
func New[V any](catalog string, ttl time.Duration) *Cache[V] {
	if ttl <= 0 {
		ttl = DefaultTTL()
	}
	c := &Cache[V]{
		catalog: catalog,
		ttl:     ttl,
		entries: make(map[string]entry[V]),
	}
	register(catalog, c)
	return c
}

// DefaultTTL reads CACHE_TTL (a Go duration such as "45s") on every call
// and falls back to 30s. An invalid or missing value keeps the default
// instead of failing the boot: a typo in an optional tuning knob must not
// take the API down.
func DefaultTTL() time.Duration {
	if raw := os.Getenv("CACHE_TTL"); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d > 0 {
			return d
		}
	}
	return defaultTTL
}

// Get returns the cached value for key. A missing or expired entry is a
// miss: an expired entry is dropped immediately (lazy expiration) and the
// outcome is recorded for the cache dashboard.
func (c *Cache[V]) Get(key string) (V, bool) {
	c.mu.RLock()
	e, ok := c.entries[key]
	c.mu.RUnlock()

	if ok && time.Now().Before(e.expiresAt) {
		metrics.CacheHit(c.catalog)
		return e.value, true
	}

	if ok {
		// The entry expired between the read and now. Re-check under the
		// write lock: a concurrent Set may have refreshed it meanwhile, and
		// deleting a fresh entry would force an unnecessary miss.
		c.mu.Lock()
		if cur, still := c.entries[key]; still && !time.Now().Before(cur.expiresAt) {
			delete(c.entries, key)
		}
		c.mu.Unlock()
	}

	metrics.CacheMiss(c.catalog)
	var zero V
	return zero, false
}

// Set stores value under key with the catalog's TTL.
func (c *Cache[V]) Set(key string, value V) {
	c.mu.Lock()
	c.entries[key] = entry[V]{value: value, expiresAt: time.Now().Add(c.ttl)}
	c.mu.Unlock()
}

// Clear drops every entry of this cache. Services call it after each
// successful write.
func (c *Cache[V]) Clear() {
	c.mu.Lock()
	c.entries = make(map[string]entry[V])
	c.mu.Unlock()
}

// clearer is the write surface Invalidate needs; *Cache[V] implements it
// regardless of V.
type clearer interface {
	Clear()
}

var (
	registryMu sync.RWMutex
	registry   = map[string][]clearer{}
)

func register(catalog string, c clearer) {
	registryMu.Lock()
	registry[catalog] = append(registry[catalog], c)
	registryMu.Unlock()
}

// Invalidate clears every cache registered under the given catalogs. It is
// how a write invalidates data another catalog derives: an inventory price
// feeds recipe costs and product prices, a unit multiplier feeds ingredient
// prices, so the writer drops the dependents too instead of letting them
// serve values that are stale until their TTL expires.
//
// Every catalog that actually has stores is counted once in
// cache_invalidations_total and logged, so a dashboard or the log stream
// answers "what did this write drop?" without guessing: a miss is a key
// nobody wrote yet, an invalidation is a key a write just made stale.
// Catalogs with no registered store are a silent no-op.
func Invalidate(catalogs ...string) {
	type target struct {
		name   string
		stores []clearer
	}

	registryMu.RLock()
	targets := make([]target, 0, len(catalogs))
	for _, name := range catalogs {
		stores := registry[name]
		if len(stores) == 0 {
			continue
		}
		targets = append(targets, target{name: name, stores: stores})
	}
	registryMu.RUnlock()

	for _, t := range targets {
		for _, c := range t.stores {
			c.Clear()
		}
		// Counted per catalog, not per store: the lists and rows stores of
		// one catalog are a single logical invalidation.
		metrics.CacheInvalidated(t.name)
		slog.Info("cache invalidated",
			slog.String("catalog", t.name),
			slog.Int("stores", len(t.stores)),
		)
	}
}
