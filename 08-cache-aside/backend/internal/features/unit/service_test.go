package unit

import (
	"context"
	"testing"

	"cache-aside/internal/platform/apperr"
)

type fakeUnitRepo struct {
	units   map[int]Unit
	inUse   bool
	created *Unit
	updated *UnitPatch
	deleted int
}

func newFakeUnitRepo() *fakeUnitRepo {
	return &fakeUnitRepo{units: map[int]Unit{}}
}

func (f *fakeUnitRepo) List(context.Context) ([]Unit, error) { return nil, nil }

func (f *fakeUnitRepo) Get(_ context.Context, id int) (Unit, error) {
	u, ok := f.units[id]
	if !ok {
		return Unit{}, apperr.NotFound("unit not found")
	}
	return u, nil
}

func (f *fakeUnitRepo) InUse(context.Context, int) (bool, error) { return f.inUse, nil }

func (f *fakeUnitRepo) Create(_ context.Context, in Unit) (Unit, error) {
	f.created = &in
	in.ID = 1
	return in, nil
}

func (f *fakeUnitRepo) Update(_ context.Context, id int, patch UnitPatch) (Unit, error) {
	f.updated = &patch
	return Unit{ID: id}, nil
}

func (f *fakeUnitRepo) Delete(_ context.Context, id int) error {
	f.deleted = id
	return nil
}

func TestUnitCreateValidates(t *testing.T) {
	cases := []struct {
		name string
		in   Unit
	}{
		{"empty name", Unit{Name: "", Abbreviation: "g", BaseMultiplier: 1, UnitType: "MASA"}},
		{"empty abbreviation", Unit{Name: "Gramo", Abbreviation: "", BaseMultiplier: 1, UnitType: "MASA"}},
		{"zero multiplier", Unit{Name: "Gramo", Abbreviation: "g", BaseMultiplier: 0, UnitType: "MASA"}},
		{"bad type", Unit{Name: "Gramo", Abbreviation: "g", BaseMultiplier: 1, UnitType: "PESO"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeUnitRepo()
			svc := NewService(repo)
			if _, err := svc.Create(context.Background(), tc.in); apperr.KindOf(err) != apperr.KindInvalid {
				t.Fatalf("err = %v, want KindInvalid", err)
			}
			if repo.created != nil {
				t.Fatal("repository Create should not be called")
			}
		})
	}
}

func TestUnitCreateNormalizesFields(t *testing.T) {
	repo := newFakeUnitRepo()
	svc := NewService(repo)

	created, err := svc.Create(context.Background(), Unit{
		Name:           "  Gramo  ",
		Abbreviation:   "  g  ",
		BaseMultiplier: 1,
		UnitType:       " masa ",
	})
	if err != nil {
		t.Fatalf("Create returned error: %v", err)
	}
	if created.Name != "Gramo" || created.Abbreviation != "g" || created.UnitType != "MASA" {
		t.Fatalf("created = %#v", created)
	}
}

func TestUnitUpdateTypeChangeBlockedWhenInUse(t *testing.T) {
	repo := newFakeUnitRepo()
	repo.units[1] = Unit{ID: 1, Name: "Gramo", Abbreviation: "g", BaseMultiplier: 1, UnitType: "MASA"}
	repo.inUse = true
	svc := NewService(repo)

	newType := "VOLUMEN"
	_, err := svc.Update(context.Background(), 1, UnitPatch{UnitType: &newType})
	if apperr.KindOf(err) != apperr.KindConflict {
		t.Fatalf("err = %v, want KindConflict", err)
	}
	if repo.updated != nil {
		t.Fatal("repository Update should not be called")
	}
}

func TestUnitUpdateTypeUnchangedWhenInUse(t *testing.T) {
	repo := newFakeUnitRepo()
	repo.units[1] = Unit{ID: 1, Name: "Gramo", Abbreviation: "g", BaseMultiplier: 1, UnitType: "MASA"}
	repo.inUse = true
	svc := NewService(repo)

	sameType := "MASA"
	if _, err := svc.Update(context.Background(), 1, UnitPatch{UnitType: &sameType}); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if repo.updated == nil {
		t.Fatal("repository Update was not called")
	}
}

func TestUnitUpdateMultiplierAllowedWhenInUse(t *testing.T) {
	repo := newFakeUnitRepo()
	repo.units[1] = Unit{ID: 1, Name: "Gramo", Abbreviation: "g", BaseMultiplier: 1, UnitType: "MASA"}
	repo.inUse = true
	svc := NewService(repo)

	multiplier := 2.0
	if _, err := svc.Update(context.Background(), 1, UnitPatch{BaseMultiplier: &multiplier}); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if repo.updated == nil || repo.updated.BaseMultiplier == nil {
		t.Fatal("repository Update was not called with the multiplier")
	}
}

func TestUnitUpdateRejectsEmptyPatch(t *testing.T) {
	svc := NewService(newFakeUnitRepo())
	if _, err := svc.Update(context.Background(), 1, UnitPatch{}); apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
}

func TestUnitDeleteBlockedWhenInUse(t *testing.T) {
	repo := newFakeUnitRepo()
	repo.inUse = true
	svc := NewService(repo)

	if err := svc.Delete(context.Background(), 1); apperr.KindOf(err) != apperr.KindConflict {
		t.Fatalf("err = %v, want KindConflict", err)
	}
	if repo.deleted != 0 {
		t.Fatal("repository Delete should not be called")
	}
}

func TestUnitDeleteWhenUnused(t *testing.T) {
	repo := newFakeUnitRepo()
	svc := NewService(repo)

	if err := svc.Delete(context.Background(), 7); err != nil {
		t.Fatalf("Delete returned error: %v", err)
	}
	if repo.deleted != 7 {
		t.Fatalf("deleted id = %d, want 7", repo.deleted)
	}
}
