package cache

import (
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func TestMain(m *testing.M) {
	// Invalidate logs through the default logger; keep the test output clean.
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	os.Exit(m.Run())
}

// invalidations returns the current value of cache_invalidations_total for
// one catalog, 0 when it has never been incremented.
func invalidations(t *testing.T, catalog string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather metrics: %v", err)
	}
	for _, mf := range families {
		if mf.GetName() != "cache_invalidations_total" {
			continue
		}
		for _, m := range mf.GetMetric() {
			for _, l := range m.GetLabel() {
				if l.GetName() == "catalog" && l.GetValue() == catalog {
					return m.GetCounter().GetValue()
				}
			}
		}
	}
	return 0
}

func TestGetMissesOnEmpty(t *testing.T) {
	c := New[int]("test-empty", time.Minute)

	if v, ok := c.Get("k"); ok {
		t.Fatalf("Get on an empty cache = (%d, true), want miss", v)
	}
}

func TestSetThenGetIsHit(t *testing.T) {
	c := New[int]("test-hit", time.Minute)
	c.Set("k", 42)

	v, ok := c.Get("k")
	if !ok {
		t.Fatal("Get after Set = miss, want hit")
	}
	if v != 42 {
		t.Fatalf("Get = %d, want 42", v)
	}
}

func TestEntryExpiresAfterTTL(t *testing.T) {
	c := New[int]("test-ttl", 10*time.Millisecond)
	c.Set("k", 1)

	// Lazy expiration: nothing runs in the background, so the entry is
	// still there until someone reads it.
	time.Sleep(20 * time.Millisecond)

	if _, ok := c.Get("k"); ok {
		t.Fatal("Get after the TTL = hit, want lazy expiration to drop it")
	}
	// The expired entry was dropped on read, not merely ignored.
	c.mu.RLock()
	_, remains := c.entries["k"]
	c.mu.RUnlock()
	if remains {
		t.Fatal("expired entry still in the map after Get")
	}
}

func TestClearDropsEverything(t *testing.T) {
	c := New[int]("test-clear", time.Minute)
	c.Set("a", 1)
	c.Set("b", 2)
	c.Clear()

	if _, ok := c.Get("a"); ok {
		t.Fatal("Get after Clear = hit, want miss")
	}
	if _, ok := c.Get("b"); ok {
		t.Fatal("Get after Clear = hit, want miss")
	}
}

func TestInvalidateClearsOnlyNamedCatalogs(t *testing.T) {
	inv := New[int]("test-inv-recipes", time.Minute)
	other := New[int]("test-inv-products", time.Minute)
	inv.Set("k", 1)
	other.Set("k", 2)

	Invalidate("test-inv-recipes")

	if _, ok := inv.Get("k"); ok {
		t.Fatal("named catalog still has its entry after Invalidate")
	}
	if v, ok := other.Get("k"); !ok || v != 2 {
		t.Fatalf("unrelated catalog = (%d, %v), want untouched", v, ok)
	}
}

func TestInvalidateUnknownCatalogIsNoop(t *testing.T) {
	c := New[int]("test-unknown-target", time.Minute)
	c.Set("k", 1)

	Invalidate("never-registered")

	if v, ok := c.Get("k"); !ok || v != 1 {
		t.Fatalf("Get = (%d, %v), want the entry untouched", v, ok)
	}
}

func TestDefaultTTL(t *testing.T) {
	if got := DefaultTTL(); got != defaultTTL {
		t.Fatalf("DefaultTTL() = %v with no env, want %v", got, defaultTTL)
	}

	t.Setenv("CACHE_TTL", "45s")
	if got := DefaultTTL(); got != 45*time.Second {
		t.Fatalf("DefaultTTL() = %v with CACHE_TTL=45s, want 45s", got)
	}

	t.Setenv("CACHE_TTL", "not-a-duration")
	if got := DefaultTTL(); got != defaultTTL {
		t.Fatalf("DefaultTTL() = %v with an invalid env, want the default %v", got, defaultTTL)
	}

	t.Setenv("CACHE_TTL", "-5s")
	if got := DefaultTTL(); got != defaultTTL {
		t.Fatalf("DefaultTTL() = %v with a non-positive env, want the default %v", got, defaultTTL)
	}
}

func TestNewNonPositiveTTLFallsBackToDefault(t *testing.T) {
	c := New[int]("test-fallback-ttl", 0)
	if c.ttl != defaultTTL {
		t.Fatalf("ttl = %v, want the default %v", c.ttl, defaultTTL)
	}
}

// A write drops the whole catalog and the dashboard must see it as such:
// the counter moves once per catalog — the lists and rows stores are one
// logical invalidation, not two — while a catalog nobody registered
// stays a silent no-op.
func TestInvalidateCountsTheCatalog(t *testing.T) {
	New[int]("test-counted", time.Minute)
	New[int]("test-counted", time.Minute) // the second store of the catalog

	before := invalidations(t, "test-counted")
	Invalidate("test-counted")
	if got := invalidations(t, "test-counted") - before; got != 1 {
		t.Fatalf("cache_invalidations_total moved by %v, want 1 (once per catalog, not per store)", got)
	}

	unknown := invalidations(t, "test-counted-unknown")
	Invalidate("test-counted-unknown")
	if got := invalidations(t, "test-counted-unknown") - unknown; got != 0 {
		t.Fatalf("unknown catalog counted %v invalidations, want 0", got)
	}
}
