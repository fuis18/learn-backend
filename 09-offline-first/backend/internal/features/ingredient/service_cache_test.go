package ingredient

import (
	"context"
	"testing"
	"time"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/cache"
)

// cacheRepo wraps the shared fake with a read counter and a seeded catalog,
// so a test can tell a cache hit (repository untouched) from a miss and
// still see rows after a write.
type cacheRepo struct {
	*fakeRepo
	rows      []Ingredient
	listCalls int
	getCalls  int
}

func newCacheRepo() *cacheRepo {
	return &cacheRepo{
		fakeRepo: &fakeRepo{units: map[int]UnitRef{
			1: {ID: 1, IsPrimary: true, UnitType: "MASS"},
		}},
		rows: []Ingredient{{ID: 1, Name: "Flour", UnitID: 1}},
	}
}

func (r *cacheRepo) List(context.Context, ListFilter) ([]Ingredient, error) {
	r.listCalls++
	out := make([]Ingredient, len(r.rows))
	copy(out, r.rows)
	return out, nil
}

func (r *cacheRepo) Get(_ context.Context, id int) (Ingredient, error) {
	r.getCalls++
	for _, ing := range r.rows {
		if ing.ID == id {
			return ing, nil
		}
	}
	return Ingredient{}, apperr.NotFound("ingredient not found")
}

func (r *cacheRepo) Create(_ context.Context, in IngredientInput) (Ingredient, error) {
	ing := Ingredient{ID: len(r.rows) + 1, Name: in.Name, Stock: in.Stock, UnitID: in.UnitID}
	r.rows = append(r.rows, ing)
	return ing, nil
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

	// A stock patch skips the name lookup, so the fake only sees the write.
	stock := 5.0
	if _, err := svc.Update(ctx, 1, IngredientPatch{Stock: &stock}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, err := svc.Get(ctx, 1); err != nil {
		t.Fatalf("Get after Update: %v", err)
	}
	if repo.getCalls != 2 {
		t.Fatalf("repository Get called %d times after the update, want 2 (Update must invalidate the row)", repo.getCalls)
	}
}

func TestCreateInvalidatesTheListCache(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if _, err := svc.Create(ctx, IngredientInput{Name: "Sugar", Stock: 1, UnitID: 1}); err != nil {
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
		t.Fatalf("List after Create returned %d ingredients, want 2", len(after))
	}
}

// An ingredient write can move the ingredient to another base unit, which
// changes the cheapest price per base unit recipes and products derive;
// inventory rows also embed the ingredient name. Those catalogs must be
// dropped together with the ingredient one. Only the registration name
// matters here, hence the placeholder value type.
func TestWriteInvalidatesDependentCatalogs(t *testing.T) {
	inventoryCache := cache.New[[]int]("inventory", time.Minute)
	recipeCache := cache.New[[]int]("recipe", time.Minute)
	productCache := cache.New[[]int]("product", time.Minute)
	inventoryCache.Set("k", []int{1})
	recipeCache.Set("k", []int{1})
	productCache.Set("k", []int{1})

	svc := NewService(newCacheRepo())
	if _, err := svc.Create(context.Background(), IngredientInput{Name: "Sugar", Stock: 1, UnitID: 1}); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, ok := inventoryCache.Get("k"); ok {
		t.Fatal("inventory cache survived an ingredient write: inventory rows embed the ingredient name")
	}
	if _, ok := recipeCache.Get("k"); ok {
		t.Fatal("recipe cache survived an ingredient write: recipe costs read the ingredient price view")
	}
	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived an ingredient write: product prices read the ingredient price view")
	}
}
