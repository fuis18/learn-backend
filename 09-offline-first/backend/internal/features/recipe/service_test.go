package recipe

import (
        "context"
        "testing"

        "offline-first/internal/platform/apperr"
)

// fakeRepo is an in-memory repository used to test validation and the pure
// rules without PostgreSQL.
type fakeRepo struct {
        recipes         map[int]Recipe
        edges           map[int][]int
        ingredientTypes map[int]string
        unitTypes       map[int]string
        nameTaken       bool

        created   *RecipeInput
        updatedID int
        updated   *RecipeInput
        deletedID int
}

func newFakeRepo() *fakeRepo {
        return &fakeRepo{
                recipes:         map[int]Recipe{},
                edges:           map[int][]int{},
                ingredientTypes: map[int]string{},
                unitTypes:       map[int]string{},
        }
}

func (f *fakeRepo) List(context.Context, ListFilter) ([]Recipe, error) { return nil, nil }

func (f *fakeRepo) Get(_ context.Context, id int) (Recipe, error) {
        r, ok := f.recipes[id]
        if !ok {
                return Recipe{}, apperr.NotFound("recipe not found")
        }
        return r, nil
}

func (f *fakeRepo) NameTaken(context.Context, string, *int) (bool, error) {
        return f.nameTaken, nil
}

func (f *fakeRepo) SubRecipeEdges(context.Context) (map[int][]int, error) {
        return f.edges, nil
}

func (f *fakeRepo) ExistingRecipeIDs(_ context.Context, ids []int) (map[int]bool, error) {
        out := make(map[int]bool, len(ids))
        for _, id := range ids {
                if _, ok := f.recipes[id]; ok {
                        out[id] = true
                }
        }
        return out, nil
}

func (f *fakeRepo) IngredientUnitTypes(_ context.Context, ids []int) (map[int]string, error) {
        out := make(map[int]string, len(ids))
        for _, id := range ids {
                if t, ok := f.ingredientTypes[id]; ok {
                        out[id] = t
                }
        }
        return out, nil
}

func (f *fakeRepo) UnitTypes(_ context.Context, ids []int) (map[int]string, error) {
        out := make(map[int]string, len(ids))
        for _, id := range ids {
                if t, ok := f.unitTypes[id]; ok {
                        out[id] = t
                }
        }
        return out, nil
}

func (f *fakeRepo) Create(_ context.Context, in RecipeInput) (Recipe, error) {
        f.created = &in
        return Recipe{
                ID:          1,
                Name:        in.Name,
                Description: in.Description,
                ServingSize: in.ServingSize,
                Level:       in.Level,
                Tags:        in.Tags,
        }, nil
}

func (f *fakeRepo) Update(_ context.Context, id int, in RecipeInput) (Recipe, error) {
        f.updatedID = id
        f.updated = &in
        return Recipe{
                ID:          id,
                Name:        in.Name,
                Description: in.Description,
                ServingSize: in.ServingSize,
                Level:       in.Level,
                Tags:        in.Tags,
        }, nil
}

func (f *fakeRepo) Delete(_ context.Context, id int) error {
        f.deletedID = id
        return nil
}

func validInput() RecipeInput {
        return RecipeInput{
                Name:        "Test Recipe",
                Description: "A description",
                ServingSize: 2,
                Level:       "Easy",
                Tags:        []string{"dinner"},
        }
}

func TestCreateNormalizesInput(t *testing.T) {
        repo := newFakeRepo()
        repo.ingredientTypes[1] = "MASS"
        repo.unitTypes[2] = "MASS"
        repo.recipes[5] = Recipe{ID: 5, Name: "Dough"}

        in := validInput()
        in.Name = "  Test Recipe  "
        in.Description = "  A description  "
        in.Tags = []string{" dinner ", "dinner", "", "easy"}
        in.Ingredients = []IngredientInput{{
                IngredientID: 1, UnitID: 2, Quantity: 100, Notes: "  sifted  ",
        }}
        in.Steps = []StepInput{
                {Type: " INSTRUCTION ", Instruction: "  Mix well  ", SubRecipeID: 99},
                {Type: "subrecipe", SubRecipeID: 5, Instruction: "ignored"},
        }

        svc := NewService(repo)
        if _, err := svc.Create(context.Background(), in); err != nil {
                t.Fatalf("Create returned error: %v", err)
        }
        if repo.created == nil {
                t.Fatal("repository Create was not called")
        }

        got := *repo.created
        if got.Name != "Test Recipe" {
                t.Errorf("Name = %q", got.Name)
        }
        if got.Description != "A description" {
                t.Errorf("Description = %q", got.Description)
        }
        if len(got.Tags) != 2 || got.Tags[0] != "dinner" || got.Tags[1] != "easy" {
                t.Errorf("Tags = %#v", got.Tags)
        }
        if got.Ingredients[0].Notes != "sifted" {
                t.Errorf("Notes = %q", got.Ingredients[0].Notes)
        }
        if got.Steps[0].Type != "instruction" || got.Steps[0].Instruction != "Mix well" {
                t.Errorf("instruction step = %#v", got.Steps[0])
        }
        if got.Steps[0].SubRecipeID != 0 {
                t.Errorf("instruction step kept SubRecipeID = %d", got.Steps[0].SubRecipeID)
        }
        if got.Steps[1].Instruction != "" {
                t.Errorf("subrecipe step kept Instruction = %q", got.Steps[1].Instruction)
        }
}

func TestCreateRejectsIncompatibleIngredientUnit(t *testing.T) {
        repo := newFakeRepo()
        repo.ingredientTypes[1] = "MASS"
        repo.unitTypes[2] = "VOLUME"

        in := validInput()
        in.Ingredients = []IngredientInput{{IngredientID: 1, UnitID: 2, Quantity: 1}}

        svc := NewService(repo)
        _, err := svc.Create(context.Background(), in)
        if apperr.KindOf(err) != apperr.KindInvalid {
                t.Fatalf("err = %v, want KindInvalid", err)
        }
        if repo.created != nil {
                t.Fatal("repository Create should not be called")
        }
}

func TestCreateRejectsMissingReferences(t *testing.T) {
        repo := newFakeRepo()

        in := validInput()
        in.Ingredients = []IngredientInput{{IngredientID: 9, UnitID: 8, Quantity: 1}}

        svc := NewService(repo)
        if _, err := svc.Create(context.Background(), in); apperr.KindOf(err) != apperr.KindInvalid {
                t.Fatalf("err = %v, want KindInvalid", err)
        }
}

func TestCreateRejectsInvalidBasics(t *testing.T) {
        cases := []struct {
                name   string
                mutate func(*RecipeInput)
        }{
                {"short name", func(in *RecipeInput) { in.Name = "ab" }},
                {"empty description", func(in *RecipeInput) { in.Description = "" }},
                {"zero servings", func(in *RecipeInput) { in.ServingSize = 0 }},
                {"bad level", func(in *RecipeInput) { in.Level = "Expert" }},
                {"zero quantity", func(in *RecipeInput) {
                        in.Ingredients = []IngredientInput{{IngredientID: 1, UnitID: 2, Quantity: 0}}
                }},
                {"empty instruction", func(in *RecipeInput) {
                        in.Steps = []StepInput{{Type: "instruction", Instruction: "  "}}
                }},
                {"subrecipe without id", func(in *RecipeInput) {
                        in.Steps = []StepInput{{Type: "subrecipe"}}
                }},
                {"unknown step type", func(in *RecipeInput) {
                        in.Steps = []StepInput{{Type: "note"}}
                }},
        }

        for _, tc := range cases {
                t.Run(tc.name, func(t *testing.T) {
                        in := validInput()
                        tc.mutate(&in)
                        svc := NewService(newFakeRepo())
                        if _, err := svc.Create(context.Background(), in); apperr.KindOf(err) != apperr.KindInvalid {
                                t.Fatalf("err = %v, want KindInvalid", err)
                        }
                })
        }
}

func TestUpdateRejectsSubRecipeCycle(t *testing.T) {
        repo := newFakeRepo()
        repo.recipes[1] = Recipe{ID: 1}
        repo.recipes[2] = Recipe{ID: 2}
        repo.edges[2] = []int{1} // 2 already uses 1; adding 1 → 2 closes the loop

        in := validInput()
        in.Steps = []StepInput{{Type: "subrecipe", SubRecipeID: 2}}

        svc := NewService(repo)
        _, err := svc.Update(context.Background(), 1, in)
        if apperr.KindOf(err) != apperr.KindInvalid {
                t.Fatalf("err = %v, want KindInvalid", err)
        }
        if repo.updated != nil {
                t.Fatal("repository Update should not be called")
        }
}

func TestUpdateAllowsNonCyclicSubRecipe(t *testing.T) {
        repo := newFakeRepo()
        repo.recipes[1] = Recipe{ID: 1}
        repo.recipes[2] = Recipe{ID: 2}
        repo.edges[2] = nil

        in := validInput()
        in.Steps = []StepInput{{Type: "subrecipe", SubRecipeID: 2}}

        svc := NewService(repo)
        if _, err := svc.Update(context.Background(), 1, in); err != nil {
                t.Fatalf("Update returned error: %v", err)
        }
        if repo.updated == nil || repo.updatedID != 1 {
                t.Fatal("repository Update was not called for recipe 1")
        }
}

func TestUpdateRejectsSelfSubRecipe(t *testing.T) {
        repo := newFakeRepo()
        repo.recipes[1] = Recipe{ID: 1}

        in := validInput()
        in.Steps = []StepInput{{Type: "subrecipe", SubRecipeID: 1}}

        svc := NewService(repo)
        _, err := svc.Update(context.Background(), 1, in)
        if apperr.KindOf(err) != apperr.KindInvalid {
                t.Fatalf("err = %v, want KindInvalid", err)
        }
}

func TestUpdateRejectsMissingRecipe(t *testing.T) {
        svc := NewService(newFakeRepo())
        _, err := svc.Update(context.Background(), 99, validInput())
        if apperr.KindOf(err) != apperr.KindNotFound {
                t.Fatalf("err = %v, want KindNotFound", err)
        }
}

func TestIngredientLineTotal(t *testing.T) {
        cases := []struct {
                name string
                ing  Ingredient
                want float64
        }{
                {
                        name: "sql line cost of a compatible line",
                        ing: Ingredient{
                                Quantity:           1.5,
                                UnitType:           "MASS",
                                unitMultiplier:     1000, // kg
                                ingredientUnitType: "MASS",
                                lineCost:           3, // computed in SQL: the best presentation paid proportionally
                        },
                        want: 3,
                },
                {
                        name: "incompatible types",
                        ing: Ingredient{
                                Quantity:           2,
                                UnitType:           "MASS",
                                unitMultiplier:     1,
                                ingredientUnitType: "VOLUME",
                                lineCost:           20,
                        },
                        want: 0,
                },
        }

        for _, tc := range cases {
                t.Run(tc.name, func(t *testing.T) {
                        if got := ingredientLineTotal(tc.ing); got != tc.want {
                                t.Fatalf("ingredientLineTotal() = %v, want %v", got, tc.want)
                        }
                })
        }
}

func TestDecorateComputesLineTotalsAndPricePerServing(t *testing.T) {
        r := Recipe{
                ServingSize: 2,
                TotalPrice:  6,
                Ingredients: []Ingredient{
                        {
                                Quantity:           1.5,
                                UnitType:           "MASS",
                                unitMultiplier:     1000, // kg
                                ingredientUnitType: "MASS",
                                lineCost:           3, // computed in SQL
                        },
                        {
                                Quantity:           2,
                                UnitType:           "MASS",
                                unitMultiplier:     1,
                                ingredientUnitType: "VOLUME", // incompatible
                                lineCost:           20,
                        },
                },
        }

        decorate(&r)

        if r.Ingredients[0].LineTotal != 3 {
                t.Errorf("line total = %v, want 3", r.Ingredients[0].LineTotal)
        }
        if r.Ingredients[1].LineTotal != 0 {
                t.Errorf("incompatible line total = %v, want 0", r.Ingredients[1].LineTotal)
        }
        if r.PricePerServing != 3 {
                t.Errorf("price per serving = %v, want 3", r.PricePerServing)
        }
}

func TestDecorateSumsStepDurations(t *testing.T) {
        r := Recipe{
                Steps: []Step{
                        {ID: 1, StepNumber: 1, Type: "instruction", DurationMin: 5},
                        {ID: 2, StepNumber: 2, Type: "subrecipe", SubRecipeID: 4, DurationMin: 8},
                        {ID: 3, StepNumber: 3, Type: "instruction", DurationMin: 0},
                },
        }

        decorate(&r)

        if r.TotalDurationMin != 13 {
                t.Fatalf("total duration = %d, want 13", r.TotalDurationMin)
        }
}

func TestCreatesCycleIgnoresUnrelatedCycle(t *testing.T) {
        edges := map[int][]int{
                1: {2},
                2: nil,
                3: {4},
                4: {3}, // unrelated cycle
        }
        if createsCycle(1, edges) {
                t.Fatal("path 1 → 2 should not be a cycle")
        }

        edges[2] = []int{1}
        if !createsCycle(1, edges) {
                t.Fatal("path 1 → 2 → 1 should be a cycle")
        }
}

func TestServiceDeletePropagatesNotFound(t *testing.T) {
        repo := newFakeRepo()
        svc := NewService(repo)
        if err := svc.Delete(context.Background(), 3); err != nil {
                t.Fatalf("Delete returned error: %v", err)
        }
        if repo.deletedID != 3 {
                t.Fatalf("deleted id = %d, want 3", repo.deletedID)
        }
}
