package unit

import (
	"context"
	"testing"
	"time"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
)

// cacheRepo is a minimal repository that records how often the service
// consulted it, so a test can tell a cache hit (repository untouched) from
// a miss.
type cacheRepo struct {
	units     []Unit
	listCalls int
	getCalls  int
}

func (r *cacheRepo) List(context.Context) ([]Unit, error) {
	r.listCalls++
	out := make([]Unit, len(r.units))
	copy(out, r.units)
	return out, nil
}

func (r *cacheRepo) Get(_ context.Context, id int) (Unit, error) {
	r.getCalls++
	for _, u := range r.units {
		if u.ID == id {
			return u, nil
		}
	}
	return Unit{}, apperr.NotFound("unit not found")
}

func (r *cacheRepo) InUse(context.Context, int) (bool, error) { return false, nil }

func (r *cacheRepo) Create(_ context.Context, in Unit) (Unit, error) {
	in.ID = len(r.units) + 1
	r.units = append(r.units, in)
	return in, nil
}

func (r *cacheRepo) Update(_ context.Context, id int, patch UnitPatch) (Unit, error) {
	for i := range r.units {
		if r.units[i].ID != id {
			continue
		}
		if patch.Name != nil {
			r.units[i].Name = *patch.Name
		}
		if patch.Abbreviation != nil {
			r.units[i].Abbreviation = *patch.Abbreviation
		}
		if patch.BaseMultiplier != nil {
			r.units[i].BaseMultiplier = *patch.BaseMultiplier
		}
		if patch.UnitType != nil {
			r.units[i].UnitType = *patch.UnitType
		}
		return r.units[i], nil
	}
	return Unit{}, apperr.NotFound("unit not found")
}

func (r *cacheRepo) Delete(_ context.Context, id int) error {
	for i := range r.units {
		if r.units[i].ID == id {
			r.units = append(r.units[:i], r.units[i+1:]...)
			return nil
		}
	}
	return apperr.NotFound("unit not found")
}

func seedRepo() *cacheRepo {
	return &cacheRepo{units: []Unit{{
		ID: 1, Name: "Gram", Abbreviation: "g", BaseMultiplier: 1, UnitType: "MASS",
	}}}
}

func TestListIsServedFromCacheAfterFirstRead(t *testing.T) {
	repo := seedRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx); err != nil {
		t.Fatalf("first List: %v", err)
	}
	if _, err := svc.List(ctx); err != nil {
		t.Fatalf("second List: %v", err)
	}

	if repo.listCalls != 1 {
		t.Fatalf("repository List called %d times, want 1 (the second read must be a cache hit)", repo.listCalls)
	}
}

func TestCreateInvalidatesTheListCache(t *testing.T) {
	repo := seedRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx); err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := svc.Create(ctx, Unit{
		Name: "Liter", Abbreviation: "l", BaseMultiplier: 1, UnitType: "VOLUME",
	}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	after, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("List after Create: %v", err)
	}
	if repo.listCalls != 2 {
		t.Fatalf("repository List called %d times, want 2 (Create must invalidate the cached list)", repo.listCalls)
	}
	if len(after) != 2 {
		t.Fatalf("List after Create returned %d units, want 2", len(after))
	}
}

func TestGetIsServedFromCacheUntilUpdateInvalidates(t *testing.T) {
	repo := seedRepo()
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

	name := "Gramo"
	if _, err := svc.Update(ctx, 1, UnitPatch{Name: &name}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := svc.Get(ctx, 1); err != nil {
		t.Fatalf("Get after Update: %v", err)
	}
	if repo.getCalls != 2 {
		t.Fatalf("repository Get called %d times after the update, want 2 (Update must invalidate the row)", repo.getCalls)
	}
}

// A base_multiplier update changes data other catalogs derive (ingredient
// prices, recipe costs, product prices), so those caches must go too. Only
// the registration name matters here, hence the placeholder value type.
func TestMultiplierUpdateInvalidatesDependentCatalogs(t *testing.T) {
	recipeCache := cache.New[[]int]("recipe", time.Minute)
	productCache := cache.New[[]int]("product", time.Minute)
	recipeCache.Set("k", []int{1})
	productCache.Set("k", []int{1})

	svc := NewService(seedRepo())
	multiplier := 2.0
	if _, err := svc.Update(context.Background(), 1, UnitPatch{BaseMultiplier: &multiplier}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if _, ok := recipeCache.Get("k"); ok {
		t.Fatal("recipe cache survived a base_multiplier update")
	}
	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived a base_multiplier update")
	}
}

// An abbreviation update reaches the product rows: they embed
// unit_abbreviation, so the product cache must go with the dependent
// catalogs the same way a base_multiplier update drops it.
func TestAbbreviationUpdateInvalidatesProductCache(t *testing.T) {
	recipeCache := cache.New[[]int]("recipe", time.Minute)
	productCache := cache.New[[]int]("product", time.Minute)
	recipeCache.Set("k", []int{1})
	productCache.Set("k", []int{1})

	svc := NewService(seedRepo())
	abbr := "gram"
	if _, err := svc.Update(context.Background(), 1, UnitPatch{Abbreviation: &abbr}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if _, ok := recipeCache.Get("k"); ok {
		t.Fatal("recipe cache survived an abbreviation update: recipe rows embed the unit")
	}
	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived an abbreviation update: product rows embed unit_abbreviation")
	}
}

// A name-only update touches neither base_multiplier (so no cost is
// recalculated) nor abbreviation (product rows do not embed the unit
// name), so the product cache must survive even though recipes (whose rows
// embed the unit) are dropped.
func TestNameOnlyUpdateKeepsProductCache(t *testing.T) {
	recipeCache := cache.New[[]int]("recipe", time.Minute)
	productCache := cache.New[[]int]("product", time.Minute)
	recipeCache.Set("k", []int{1})
	productCache.Set("k", []int{1})

	svc := NewService(seedRepo())
	name := "Mass"
	if _, err := svc.Update(context.Background(), 1, UnitPatch{Name: &name}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if _, ok := recipeCache.Get("k"); ok {
		t.Fatal("recipe cache survived an update: recipe rows embed the unit")
	}
	if _, ok := productCache.Get("k"); !ok {
		t.Fatal("product cache was dropped by an update that recalculated no cost")
	}
}
