package inventory

import (
	"context"
	"testing"
	"time"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
)

// cacheRepo is an in-memory repository that counts reads, so a test can tell
// a cache hit (repository untouched) from a miss, and serves seeded rows
// the way the real one would.
type cacheRepo struct {
	rows      []Inventory
	listCalls int
	getCalls  int
}

func newCacheRepo() *cacheRepo {
	return &cacheRepo{rows: []Inventory{{
		ID: 1, Name: "Flour — 1 kg", Price: 10, IngredientID: 1,
		SupplierID: 1, PackageQuantity: 1, UnitID: 1,
	}}}
}

func (r *cacheRepo) List(context.Context, ListFilter) ([]Inventory, error) {
	r.listCalls++
	out := make([]Inventory, len(r.rows))
	copy(out, r.rows)
	return out, nil
}

func (r *cacheRepo) Get(_ context.Context, id int) (Inventory, error) {
	r.getCalls++
	for _, item := range r.rows {
		if item.ID == id {
			return item, nil
		}
	}
	return Inventory{}, apperr.NotFound("inventory item not found")
}

func (r *cacheRepo) SupplierExists(context.Context, int64) (bool, error) { return true, nil }

func (r *cacheRepo) Create(_ context.Context, in InventoryInput) (Inventory, error) {
	item := Inventory{
		ID: len(r.rows) + 1, Price: in.Price, IngredientID: in.IngredientID,
		SupplierID: in.SupplierID, PackageQuantity: in.PackageQuantity, UnitID: in.UnitID,
	}
	r.rows = append(r.rows, item)
	return item, nil
}

func (r *cacheRepo) Update(_ context.Context, id int, patch InventoryPatch) (Inventory, error) {
	for i := range r.rows {
		if r.rows[i].ID != id {
			continue
		}
		if patch.Price != nil {
			r.rows[i].Price = *patch.Price
		}
		if patch.IngredientID != nil {
			r.rows[i].IngredientID = *patch.IngredientID
		}
		if patch.SupplierID != nil {
			r.rows[i].SupplierID = *patch.SupplierID
		}
		if patch.PackageQuantity != nil {
			r.rows[i].PackageQuantity = *patch.PackageQuantity
		}
		if patch.UnitID != nil {
			r.rows[i].UnitID = *patch.UnitID
		}
		return r.rows[i], nil
	}
	return Inventory{}, apperr.NotFound("inventory item not found")
}

func (r *cacheRepo) Delete(_ context.Context, id int) error {
	for i := range r.rows {
		if r.rows[i].ID == id {
			r.rows = append(r.rows[:i], r.rows[i+1:]...)
			return nil
		}
	}
	return apperr.NotFound("inventory item not found")
}

func (r *cacheRepo) IngredientUnit(context.Context, int) (int, string, error) {
	return 1, "MASS", nil
}

func (r *cacheRepo) UnitType(context.Context, int) (string, error) { return "MASS", nil }

// The remaining repository methods are only reached by Quote, which these
// tests do not exercise; the interface still requires them.
func (r *cacheRepo) Unit(context.Context, int) (UnitRef, error) { return UnitRef{ID: 1}, nil }

func (r *cacheRepo) Ingredient(context.Context, int) (IngredientRef, UnitRef, error) {
	return IngredientRef{ID: 1}, UnitRef{ID: 1}, nil
}

func (r *cacheRepo) Quote(context.Context, int, string, float64) ([]QuoteCandidate, error) {
	return nil, nil
}

func TestListIsServedFromCacheAfterFirstRead(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("first List: %v", err)
	}
	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("second List: %v", err)
	}

	if repo.listCalls != 1 {
		t.Fatalf("repository List called %d times, want 1 (the second read must be a cache hit)", repo.listCalls)
	}
}

func TestGetIsServedFromCacheUntilUpdateInvalidates(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		if _, err := svc.Get(ctx, 1); err != nil {
			t.Fatalf("Get #%d: %v", i+1, err)
		}
	}
	if repo.getCalls != 1 {
		t.Fatalf("repository Get called %d times after 3 reads, want 1", repo.getCalls)
	}

	// Update reads the current row straight from the repository (it needs
	// the unpatched state, not a cached copy), which accounts for the
	// middle call; the read after the update is the cache miss the
	// invalidation forces.
	price := 12.0
	if _, err := svc.Update(ctx, 1, InventoryPatch{Price: &price}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := svc.Get(ctx, 1); err != nil {
		t.Fatalf("Get after Update: %v", err)
	}
	if repo.getCalls != 3 {
		t.Fatalf("repository Get called %d times after the update, want 3 (1 cached read + Update's own read + the miss the invalidation forces)", repo.getCalls)
	}
}

// The ingredientId filter is part of the cache key: two accordions asking
// for different ingredients must not share one entry.
func TestListCachesEachIngredientFilterSeparately(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx, ListFilter{IngredientID: 1}); err != nil {
		t.Fatalf("first List: %v", err)
	}
	if _, err := svc.List(ctx, ListFilter{IngredientID: 1}); err != nil {
		t.Fatalf("second List: %v", err)
	}
	if repo.listCalls != 1 {
		t.Fatalf("repository List called %d times for the same filter, want 1", repo.listCalls)
	}

	if _, err := svc.List(ctx, ListFilter{IngredientID: 2}); err != nil {
		t.Fatalf("List with another ingredient: %v", err)
	}
	if repo.listCalls != 2 {
		t.Fatalf("repository List called %d times, want 2 (a new ingredient is a new entry)", repo.listCalls)
	}
}

func TestCreateInvalidatesTheListCache(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := svc.Create(ctx, InventoryInput{Price: 10, IngredientID: 1, SupplierID: 1, PackageQuantity: 1}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	after, err := svc.List(ctx, ListFilter{})
	if err != nil {
		t.Fatalf("List after Create: %v", err)
	}
	if repo.listCalls != 2 {
		t.Fatalf("repository List called %d times, want 2 (Create must invalidate the cached list)", repo.listCalls)
	}
	if len(after) != 2 {
		t.Fatalf("List after Create returned %d offers, want 2", len(after))
	}
}

// A price, package or unit change can move the ingredient's cheapest price
// per base unit, and that number is what recipe costs and product prices
// cache: an inventory write must drop both catalogs. Only the registration
// name matters here, hence the placeholder value type.
func TestWriteInvalidatesDependentCatalogs(t *testing.T) {
	recipeCache := cache.New[[]int]("recipe", time.Minute)
	productCache := cache.New[[]int]("product", time.Minute)
	recipeCache.Set("k", []int{1})
	productCache.Set("k", []int{1})

	svc := NewService(newCacheRepo())
	if _, err := svc.Create(context.Background(), InventoryInput{Price: 10, IngredientID: 1, SupplierID: 1, PackageQuantity: 1}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, ok := recipeCache.Get("k"); ok {
		t.Fatal("recipe cache survived an inventory write: recipe costs read the cheapest price per base unit")
	}
	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived an inventory write: product prices read the cheapest price per base unit")
	}
}
