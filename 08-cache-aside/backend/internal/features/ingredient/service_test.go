package ingredient

import (
        "context"
        "testing"

        "cache-aside/internal/platform/apperr"
)

// fakeRepo is an in-memory repository used to test the service rules without
// PostgreSQL.
type fakeRepo struct {
        units        map[int]UnitRef
        nameTaken    bool
        incompatible bool

        created *IngredientInput
        updated *IngredientPatch
        deleted int
}

func newFakeRepo() *fakeRepo {
        return &fakeRepo{units: map[int]UnitRef{}}
}

func (f *fakeRepo) List(context.Context, ListFilter) ([]Ingredient, error) { return nil, nil }

func (f *fakeRepo) Get(context.Context, int) (Ingredient, error) {
        return Ingredient{}, apperr.NotFound("ingredient not found")
}

func (f *fakeRepo) NameTaken(context.Context, string, *int) (bool, error) {
        return f.nameTaken, nil
}

func (f *fakeRepo) Unit(_ context.Context, id int) (UnitRef, error) {
        u, ok := f.units[id]
        if !ok {
                return UnitRef{}, apperr.NotFound("unit not found")
        }
        return u, nil
}

func (f *fakeRepo) IncompatibleUnit(context.Context, int, int) (bool, error) {
        return f.incompatible, nil
}

func (f *fakeRepo) Create(_ context.Context, in IngredientInput) (Ingredient, error) {
        f.created = &in
        return Ingredient{ID: 1, Name: in.Name, UnitID: in.UnitID}, nil
}

func (f *fakeRepo) Update(_ context.Context, id int, patch IngredientPatch) (Ingredient, error) {
        f.updated = &patch
        return Ingredient{ID: id}, nil
}

func (f *fakeRepo) Delete(_ context.Context, id int) error {
        f.deleted = id
        return nil
}

func TestCreateRejectsNonPrimaryUnit(t *testing.T) {
        repo := newFakeRepo()
        repo.units[2] = UnitRef{ID: 2, Name: "Kilogramo", UnitType: "MASA", IsPrimary: false}

        svc := NewService(repo)
        if _, err := svc.Create(context.Background(), IngredientInput{Name: "Flour", UnitID: 2}); apperr.KindOf(err) != apperr.KindInvalid {
                t.Fatalf("err = %v, want KindInvalid", err)
        }
        if repo.created != nil {
                t.Fatal("repository Create should not be called")
        }
}

func TestCreateRejectsMissingUnit(t *testing.T) {
        svc := NewService(newFakeRepo())

        if _, err := svc.Create(context.Background(), IngredientInput{Name: "Flour", UnitID: 99}); apperr.KindOf(err) != apperr.KindInvalid {
                t.Fatalf("err = %v, want KindInvalid", err)
        }
}

func TestCreateAcceptsPrimaryUnit(t *testing.T) {
        repo := newFakeRepo()
        repo.units[3] = UnitRef{ID: 3, Name: "Gramo", UnitType: "MASA", IsPrimary: true}

        svc := NewService(repo)
        if _, err := svc.Create(context.Background(), IngredientInput{Name: "Flour", UnitID: 3}); err != nil {
                t.Fatalf("Create returned error: %v", err)
        }
        if repo.created == nil || repo.created.UnitID != 3 {
                t.Fatal("repository Create was not called with unit 3")
        }
}

func TestUpdateRejectsNonPrimaryUnit(t *testing.T) {
        repo := newFakeRepo()
        repo.units[2] = UnitRef{ID: 2, Name: "Kilogramo", UnitType: "MASA", IsPrimary: false}

        svc := NewService(repo)
        unitID := 2
        if _, err := svc.Update(context.Background(), 1, IngredientPatch{UnitID: &unitID}); apperr.KindOf(err) != apperr.KindInvalid {
                t.Fatalf("err = %v, want KindInvalid", err)
        }
        if repo.updated != nil {
                t.Fatal("repository Update should not be called")
        }
}

func TestUpdateAcceptsPrimaryUnit(t *testing.T) {
        repo := newFakeRepo()
        repo.units[3] = UnitRef{ID: 3, Name: "Gramo", UnitType: "MASA", IsPrimary: true}

        svc := NewService(repo)
        unitID := 3
        if _, err := svc.Update(context.Background(), 1, IngredientPatch{UnitID: &unitID}); err != nil {
                t.Fatalf("Update returned error: %v", err)
        }
        if repo.updated == nil || repo.updated.UnitID == nil || *repo.updated.UnitID != 3 {
                t.Fatal("repository Update was not called with unit 3")
        }
}
