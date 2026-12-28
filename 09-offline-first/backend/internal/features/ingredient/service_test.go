package ingredient

import (
	"context"
	"testing"

	"offline-first/internal/platform/apperr"
)

// fakeRepo is an in-memory repository used to test the service rules without
// PostgreSQL.
type fakeRepo struct {
	units        map[int]UnitRef
	nameTaken    bool
	incompatible bool
	namesTaken   map[string]int
	bulkCreates  []importCreate
	bulkExisting []importExisting

	created *IngredientInput
	updated *IngredientPatch
	deleted int

	// ingredient is what Get returns when set; stock records what AddStock
	// was asked to add.
	ingredient *Ingredient
	stock      float64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{units: map[int]UnitRef{}}
}

func (f *fakeRepo) List(context.Context, ListFilter) ([]Ingredient, error) { return nil, nil }

func (f *fakeRepo) Get(_ context.Context, id int) (Ingredient, error) {
	if f.ingredient != nil {
		return *f.ingredient, nil
	}
	return Ingredient{}, apperr.NotFound("ingredient not found")
}

func (f *fakeRepo) NameTaken(context.Context, string, *int) (bool, error) {
	return f.nameTaken, nil
}

func (f *fakeRepo) NamesTaken(context.Context, []string) (map[string]int, error) {
	if f.namesTaken == nil {
		return map[string]int{}, nil
	}
	return f.namesTaken, nil
}

func (f *fakeRepo) Units(_ context.Context, ids []int) (map[int]UnitRef, error) {
	out := make(map[int]UnitRef, len(ids))
	for _, id := range ids {
		if u, ok := f.units[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

func (f *fakeRepo) IngredientUnitTypes(context.Context, []int) (map[int]string, error) {
	return map[int]string{}, nil
}

func (f *fakeRepo) BulkImport(_ context.Context, creates []importCreate, existing []importExisting) error {
	f.bulkCreates = creates
	f.bulkExisting = existing
	return nil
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

func (f *fakeRepo) AddStock(_ context.Context, id int, amount float64) (Ingredient, error) {
	f.stock = amount
	ing := Ingredient{ID: id, Stock: amount}
	if f.ingredient != nil {
		ing = *f.ingredient
		ing.Stock += amount
	}
	return ing, nil
}

func (f *fakeRepo) Delete(_ context.Context, id int) error {
	f.deleted = id
	return nil
}

func TestCreateRejectsNonPrimaryUnit(t *testing.T) {
	repo := newFakeRepo()
	repo.units[2] = UnitRef{ID: 2, Name: "Kilogram", UnitType: "MASS", IsPrimary: false}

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
	repo.units[3] = UnitRef{ID: 3, Name: "Gram", UnitType: "MASS", IsPrimary: true}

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
	repo.units[2] = UnitRef{ID: 2, Name: "Kilogram", UnitType: "MASS", IsPrimary: false}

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
	repo.units[3] = UnitRef{ID: 3, Name: "Gram", UnitType: "MASS", IsPrimary: true}

	svc := NewService(repo)
	unitID := 3
	if _, err := svc.Update(context.Background(), 1, IngredientPatch{UnitID: &unitID}); err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if repo.updated == nil || repo.updated.UnitID == nil || *repo.updated.UnitID != 3 {
		t.Fatal("repository Update was not called with unit 3")
	}
}

func TestAddStockRejectsNonPositiveQuantity(t *testing.T) {
	svc := NewService(newFakeRepo())

	if _, err := svc.AddStock(context.Background(), 1, StockInput{Quantity: 0}); apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
}

func TestAddStockConvertsToIngredientUnit(t *testing.T) {
	repo := newFakeRepo()
	repo.ingredient = &Ingredient{
		ID:    1,
		Unit:  UnitRef{ID: 3, UnitType: "MASS", BaseMultiplier: 1}, // grams
		Stock: 100,
	}
	repo.units[2] = UnitRef{ID: 2, UnitType: "MASS", BaseMultiplier: 1000} // kilograms

	svc := NewService(repo)
	updated, err := svc.AddStock(context.Background(), 1, StockInput{Quantity: 2, UnitID: 2})
	if err != nil {
		t.Fatalf("AddStock returned error: %v", err)
	}
	// 2 kg on a gram ingredient = +2000.
	if repo.stock != 2000 {
		t.Fatalf("added = %v, want 2000", repo.stock)
	}
	if updated.Stock != 2100 {
		t.Fatalf("stock = %v, want 2100", updated.Stock)
	}
}

func TestAddStockRejectsIncompatibleUnit(t *testing.T) {
	repo := newFakeRepo()
	repo.ingredient = &Ingredient{ID: 1, Unit: UnitRef{ID: 3, UnitType: "MASS", BaseMultiplier: 1}}
	repo.units[5] = UnitRef{ID: 5, UnitType: "VOLUME", BaseMultiplier: 1}

	svc := NewService(repo)
	if _, err := svc.AddStock(context.Background(), 1, StockInput{Quantity: 1, UnitID: 5}); apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
	if repo.stock != 0 {
		t.Fatal("repository AddStock should not be called")
	}
}

func TestImportRejectsEmptyBatch(t *testing.T) {
	svc := NewService(newFakeRepo())

	if _, err := svc.Import(context.Background(), nil); apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
}

func TestImportRejectsUnknownUnit(t *testing.T) {
	svc := NewService(newFakeRepo())

	_, err := svc.Import(context.Background(), []ImportItem{{Name: "Flour", UnitID: 99}})
	if apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
}

func TestImportCreatesIngredientsAndPresentations(t *testing.T) {
	repo := newFakeRepo()
	repo.units[3] = UnitRef{ID: 3, UnitType: "MASS", IsPrimary: true}
	repo.units[2] = UnitRef{ID: 2, UnitType: "MASS", BaseMultiplier: 1000}
	svc := NewService(repo)

	result, err := svc.Import(context.Background(), []ImportItem{{
		Name:   "Flour",
		Stock:  500,
		UnitID: 3,
		Presentations: []ImportPresentation{{
			Price:           5,
			PackageQuantity: 2,
			UnitID:          2,
		}},
	}})
	if err != nil {
		t.Fatalf("Import returned error: %v", err)
	}
	if result.Imported != 2 {
		t.Fatalf("imported = %d, want 2", result.Imported)
	}
	if len(repo.bulkCreates) != 1 || len(repo.bulkCreates[0].Presentations) != 1 {
		t.Fatalf("bulk creates = %+v, want one ingredient with one presentation", repo.bulkCreates)
	}
}

func TestImportRejectsDuplicateNameInFile(t *testing.T) {
	repo := newFakeRepo()
	repo.units[3] = UnitRef{ID: 3, UnitType: "MASS", IsPrimary: true}
	svc := NewService(repo)

	_, err := svc.Import(context.Background(), []ImportItem{
		{Name: "Flour", UnitID: 3},
		{Name: "flour", UnitID: 3},
	})
	if apperr.KindOf(err) != apperr.KindInvalid {
		t.Fatalf("err = %v, want KindInvalid", err)
	}
	if len(repo.bulkCreates) != 0 {
		t.Fatal("repository BulkImport should not be called")
	}
}
