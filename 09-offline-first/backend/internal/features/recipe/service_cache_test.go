package recipe

import (
	"context"
	"testing"
	"time"

	"offline-first/internal/platform/cache"
)

// cacheRepo wraps the shared fake with read counters, so a test can tell a
// cache hit (repository untouched) from a miss. The fake's recipes map is
// the single source of truth: List serves it, Get delegates to it.
type cacheRepo struct {
	*fakeRepo
	listCalls int
	getCalls  int
}

func newCacheRepo() *cacheRepo {
	return &cacheRepo{
		fakeRepo: &fakeRepo{recipes: map[int]Recipe{
			1: {ID: 1, Name: "Test Recipe", Level: "Easy"},
		}},
	}
}

func (r *cacheRepo) List(context.Context, ListFilter) ([]Recipe, error) {
	r.listCalls++
	out := make([]Recipe, 0, len(r.recipes))
	for _, rec := range r.recipes {
		out = append(out, rec)
	}
	return out, nil
}

func (r *cacheRepo) Get(ctx context.Context, id int) (Recipe, error) {
	r.getCalls++
	return r.fakeRepo.Get(ctx, id)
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

func TestGetIsServedFromCacheAfterFirstRead(t *testing.T) {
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
}

// A new recipe is referenced by no product yet and changes no other cost,
// so Create clears only the recipe catalog: the product cache (whose price
// reads recipes.total_price of recipes that already existed) must survive.
func TestCreateClearsOnlyTheRecipeCache(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List: %v", err)
	}
	productCache := cache.New[[]int]("product", time.Minute)
	productCache.Set("k", []int{1})

	if _, err := svc.Create(ctx, validInput()); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, ok := productCache.Get("k"); !ok {
		t.Fatal("product cache was dropped by a create that recalculated no cost")
	}
	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List after Create: %v", err)
	}
	if repo.listCalls != 2 {
		t.Fatalf("repository List called %d times, want 2 (Create must invalidate the cached list)", repo.listCalls)
	}
}

// An update recalculates the recipe costs in the repository, and product
// prices read recipes.total_price: both catalogs must go.
func TestUpdateInvalidatesDependentCatalogs(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List: %v", err)
	}
	productCache := cache.New[[]int]("product", time.Minute)
	productCache.Set("k", []int{1})

	if _, err := svc.Update(ctx, 1, validInput()); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived an update: product prices read recipes.total_price")
	}
	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List after Update: %v", err)
	}
	if repo.listCalls != 2 {
		t.Fatalf("repository List called %d times, want 2 (Update must invalidate the cached list)", repo.listCalls)
	}
}

// Deleting a recipe makes its ancestors' costs change in the same
// transaction, so the product cache goes with the recipe catalog.
func TestDeleteInvalidatesDependentCatalogs(t *testing.T) {
	repo := newCacheRepo()
	svc := NewService(repo)
	ctx := context.Background()

	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List: %v", err)
	}
	productCache := cache.New[[]int]("product", time.Minute)
	productCache.Set("k", []int{1})

	if err := svc.Delete(ctx, 1); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if _, ok := productCache.Get("k"); ok {
		t.Fatal("product cache survived a delete: ancestor recipes were recalculated")
	}
	if _, err := svc.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List after Delete: %v", err)
	}
	if repo.listCalls != 2 {
		t.Fatalf("repository List called %d times, want 2 (Delete must invalidate the cached list)", repo.listCalls)
	}
}
