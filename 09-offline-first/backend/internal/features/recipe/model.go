// Package recipe implements the recipe slice end to end: model, repository
// (pgx/SQL), service (business rules) and handler (HTTP).
//
// A recipe owns its ingredients and steps. Ingredients always point to an
// ingredient catalog row and to a unit compatible with that ingredient's
// unit; steps are either free instructions or references to another recipe
// used as a subrecipe. recipes.total_price is a cache kept up to date by the
// cost package, so reads never recurse through the subrecipe graph.
package recipe

// Recipe is the full representation returned by the API. TotalPrice comes
// from the persisted cache; PricePerServing and the ingredient line totals
// are derived by the service. TotalDurationMin is not stored either: a
// recipe can be much more than preparation plus cooking, so the total
// duration is the sum of the duration of its steps.
type Recipe struct {
	ID               int          `json:"id"`
	Name             string       `json:"name"`
	Description      string       `json:"description"`
	ServingSize      int          `json:"servingSize"`
	Level            string       `json:"level"`
	Tags             []string     `json:"tags"`
	Ingredients      []Ingredient `json:"ingredients"`
	Steps            []Step       `json:"steps"`
	TotalPrice       float64      `json:"totalPrice"`
	PricePerServing  float64      `json:"pricePerServing"`
	TotalDurationMin int          `json:"totalDurationMin"`
}

// Ingredient is one recipe line. Name and Unit are read from the ingredient
// catalog and the unit catalog so the client never has to resolve ids itself.
//
// The unexported lineCost carries the raw cost computed in SQL from the
// ingredient_unit_prices view (the cheapest price per base unit of the
// line's unit type × the quantity), which the service rounds into
// LineTotal; it is never serialized.
type Ingredient struct {
	ID           int     `json:"id"`
	Name         string  `json:"name"`
	IngredientID int     `json:"ingredientId"`
	Quantity     float64 `json:"quantity"`
	UnitID       int     `json:"unitId"`
	Unit         string  `json:"unit"`
	UnitType     string  `json:"unitType"`
	Notes        string  `json:"notes,omitempty"`
	Optional     bool    `json:"optional"`
	LineTotal    float64 `json:"lineTotal"`

	unitMultiplier     float64
	ingredientUnitType string
	lineCost           float64
}

// Step is one instruction or one reference to a subrecipe. A deleted
// subrecipe leaves SubRecipeID at zero (the foreign key sets it to NULL),
// which tells the client the reference must be fixed.
type Step struct {
	ID            int    `json:"id"`
	StepNumber    int    `json:"stepNumber"`
	Type          string `json:"type"`
	Instruction   string `json:"instruction,omitempty"`
	SubRecipeID   int    `json:"subRecipeId"`
	SubRecipeName string `json:"subRecipeName,omitempty"`
	DurationMin   int    `json:"durationMin"`
	Notes         string `json:"notes,omitempty"`
}

// IngredientInput is one ingredient line of a create/update body. The
// service validates that ingredientId and unitId exist and share a type.
type IngredientInput struct {
	IngredientID int     `json:"ingredientId"`
	UnitID       int     `json:"unitId"`
	Quantity     float64 `json:"quantity"`
	Notes        string  `json:"notes,omitempty"`
	Optional     bool    `json:"optional"`
}

// StepInput is one step of a create/update body. Step numbers are assigned
// by the server from the order in which the steps arrive. SubRecipeName is
// only used by the import body: it lets a row point at another recipe by
// name (existing or created in the same batch) and the server resolves it
// to SubRecipeID.
type StepInput struct {
	Type          string `json:"type"`
	Instruction   string `json:"instruction,omitempty"`
	SubRecipeID   int    `json:"subRecipeId,omitempty"`
	SubRecipeName string `json:"subRecipeName,omitempty"`
	DurationMin   int    `json:"durationMin,omitempty"`
	Notes         string `json:"notes,omitempty"`
}

// RecipeInput is the body of POST /api/recipes and PUT /api/recipes/{id}.
// PUT replaces ingredients and steps wholesale. There is no total duration
// field: it is derived from the steps, each of which carries its own
// durationMin.
type RecipeInput struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	ServingSize int               `json:"servingSize"`
	Level       string            `json:"level"`
	Tags        []string          `json:"tags"`
	Ingredients []IngredientInput `json:"ingredients"`
	Steps       []StepInput       `json:"steps"`
}

// ImportRequest is the import body of POST /api/recipes: the rows wrap in a
// "values" field so a single row (the create body) can be told apart from a
// batch without changing the endpoint.
type ImportRequest struct {
	Values []RecipeInput `json:"values"`
}

// ImportResult reports how many rows a bulk import created or skipped.
type ImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// ListFilter is the lookup input of GET /api/recipes. The handler fills it
// straight from the query string, the service passes it through and the
// repository turns it into SQL:
//
//	Like != ""  → name contains "like" (ILIKE, capped at searchLimit rows)
//
// With Like empty it returns the whole catalog: the recipes page lists all
// recipes, while the product bundle combobox uses ?like= to pick a plate.
type ListFilter struct {
	Like string
}
