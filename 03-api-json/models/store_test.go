package models

import (
	"reflect"
	"testing"
)

func TestNewStoreIsEmpty(t *testing.T) {
	s := NewStore()
	if got := s.List(); len(got) != 0 {
		t.Fatalf("new store should be empty, got %+v", got)
	}
	if _, ok := s.Get(1); ok {
		t.Fatal("new store should have no product 1")
	}
	if s.Delete(1) {
		t.Fatal("delete on empty store should return false")
	}
}

func TestCreateAssignsIncrementalIDs(t *testing.T) {
	s := NewStore()
	first := s.Create(Product{Name: "a", Price: 1, Stock: 1})
	second := s.Create(Product{Name: "b", Price: 2, Stock: 2})

	if first.ID != 1 || second.ID != 2 {
		t.Fatalf("ids = %d, %d; want 1, 2", first.ID, second.ID)
	}
	if first.Name != "a" || second.Name != "b" {
		t.Fatalf("names changed: %+v %+v", first, second)
	}
	if got, _ := s.Get(2); got != second {
		t.Fatalf("Get(2) = %+v, want %+v", got, second)
	}
}

func TestListReturnsEveryProduct(t *testing.T) {
	s := NewStore()
	want := []Product{
		s.Create(Product{Name: "Keyboard", Price: 50.5, Stock: 3}),
		s.Create(Product{Name: "Mouse", Price: 10, Stock: 0}),
	}
	// List does not guarantee order (map iteration), so compare as sets.
	got := s.List()
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d", len(got), len(want))
	}
	for _, p := range want {
		found := false
		for _, g := range got {
			if g == p {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%+v missing in %+v", p, got)
		}
	}
}

func TestReplace(t *testing.T) {
	s := NewStore()
	s.Create(Product{Name: "old", Price: 1, Stock: 1})

	replaced, ok := s.Replace(1, Product{Name: "new", Price: 2, Stock: 2})
	if !ok || replaced.Name != "new" || replaced.Price != 2 || replaced.Stock != 2 {
		t.Fatalf("replaced = %+v, ok = %v", replaced, ok)
	}
	if got, _ := s.Get(1); got != replaced {
		t.Fatalf("Get(1) = %+v, want %+v", got, replaced)
	}
}

func TestReplaceKeepsIDAndFailsMissing(t *testing.T) {
	s := NewStore()
	s.Create(Product{Name: "a", Price: 1, Stock: 1})

	replaced, ok := s.Replace(1, Product{ID: 99, Name: "a", Price: 1, Stock: 1})
	if !ok || replaced.ID != 1 {
		t.Fatalf("replaced = %+v, ok = %v; the store keeps the id", replaced, ok)
	}

	if _, ok := s.Replace(99, Product{Name: "a", Price: 1, Stock: 1}); ok {
		t.Fatal("replacing a missing product should return false")
	}
}

func TestUpdateAppliesOnlySetFields(t *testing.T) {
	name := "Mouse"
	price := 10.0
	stock := 0
	cases := []struct {
		name  string
		patch ProductPatch
		want  Product
	}{
		{"no fields", ProductPatch{}, Product{ID: 1, Name: "Keyboard", Price: 50.5, Stock: 3}},
		{"name only", ProductPatch{Name: &name}, Product{ID: 1, Name: "Mouse", Price: 50.5, Stock: 3}},
		{"price only", ProductPatch{Price: &price}, Product{ID: 1, Name: "Keyboard", Price: 10, Stock: 3}},
		{"stock only", ProductPatch{Stock: &stock}, Product{ID: 1, Name: "Keyboard", Price: 50.5, Stock: 0}},
		{"all fields", ProductPatch{Name: &name, Price: &price, Stock: &stock}, Product{ID: 1, Name: "Mouse", Price: 10, Stock: 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewStore()
			s.Create(Product{Name: "Keyboard", Price: 50.5, Stock: 3})

			got, ok := s.Update(1, tc.patch)
			if !ok || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %+v, ok = %v, want %+v", got, ok, tc.want)
			}
		})
	}
}

func TestUpdateMissingProduct(t *testing.T) {
	s := NewStore()
	stock := 5
	if _, ok := s.Update(99, ProductPatch{Stock: &stock}); ok {
		t.Fatal("updating a missing product should return false")
	}
}

func TestDelete(t *testing.T) {
	s := NewStore()
	s.Create(Product{Name: "a", Price: 1, Stock: 1})

	if !s.Delete(1) {
		t.Fatal("delete of an existing product should return true")
	}
	if _, ok := s.Get(1); ok {
		t.Fatal("product 1 must be gone")
	}
	if s.Delete(1) {
		t.Fatal("second delete of the same product should return false")
	}
}

func TestStoreIsSafeForConcurrentUse(t *testing.T) {
	s := NewStore()
	const writers = 8
	const writes = 100

	done := make(chan struct{})
	for w := range writers {
		go func() {
			for i := range writes {
				s.Create(Product{Name: "w", Price: float64(i), Stock: w})
				s.List()
				s.Get(w)
			}
			done <- struct{}{}
		}()
	}
	for range writers {
		<-done
	}

	if got := len(s.List()); got != writers*writes {
		t.Fatalf("len = %d, want %d", got, writers*writes)
	}
}
