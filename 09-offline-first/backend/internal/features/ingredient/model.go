// Package ingredient implements the ingredient catalog end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// An ingredient is the canonical item recipes and products point to (for
// example "Harina"). It carries the stock, measured in its own unit, and its
// price is not stored: it is derived from the inventory offers that
// contain the ingredient, taking the cheapest price per base unit of the
// ingredient's unit type.
package ingredient

// UnitRef is the unit embedded in an ingredient response. It is a small copy
// of the unit catalog fields rather than an import of the unit feature: the
// vertical slices stay independent and ingredient only needs what it shows.
type UnitRef struct {
	ID             int     `json:"id"`
	Name           string  `json:"name"`
	Abbreviation   string  `json:"abbreviation"`
	BaseMultiplier float64 `json:"baseMultiplier"`
	UnitType       string  `json:"unitType"`
	IsPrimary      bool    `json:"isPrimary"`
}

// Ingredient is one row of the ingredient catalog. Stock is how much of it
// is on hand, in its own unit; UnitCost is derived from inventory: the
// cheapest offer converted to the ingredient's own unit.
type Ingredient struct {
	ID       int     `json:"id"`
	Name     string  `json:"name"`
	Stock    float64 `json:"stock"`
	UnitID   int     `json:"unitId"`
	Unit     UnitRef `json:"unit"`
	UnitCost float64 `json:"unitCost"`
}

// IngredientInput is the body of POST /api/ingredients. Stock is optional
// (a new ingredient starts empty when it is not sent).
type IngredientInput struct {
	Name   string  `json:"name"`
	Stock  float64 `json:"stock,omitempty"`
	UnitID int     `json:"unitId"`
}

// ImportPresentation is one purchase presentation nested in an import row.
// It carries the same fields as the inventory create body; the ingredient id
// comes from the row that owns it.
type ImportPresentation struct {
	Price           float64 `json:"price"`
	PackageQuantity float64 `json:"packageQuantity"`
	UnitID          int     `json:"unitId"`
}

// ImportItem is one row of the import body of POST /api/ingredients. With
// ID set it targets an existing ingredient and only adds its presentations;
// otherwise it creates the ingredient and its presentations. Stock and unit
// are ignored for an existing target.
type ImportItem struct {
	ID            int                  `json:"id,omitempty"`
	Name          string               `json:"name"`
	Stock         float64              `json:"stock,omitempty"`
	UnitID        int                  `json:"unitId"`
	Presentations []ImportPresentation `json:"presentations,omitempty"`
}

// ImportRequest is the import body of POST /api/ingredients: the rows wrap
// in a "values" field so a single row (the create body) can be told apart
// from a batch without changing the endpoint.
type ImportRequest struct {
	Values []ImportItem `json:"values"`
}

// ImportResult reports how many rows a bulk import created or skipped.
type ImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// ListFilter is the lookup input of GET /api/ingredients. The handler fills
// it straight from the query string (raw values), the service owns it and
// the repository turns it into SQL:
//
//	Name != ""  → exact match on name (case-insensitive)
//	Like != ""  → name contains "like" (ILIKE, capped at searchLimit rows)
//
// With every field empty it selects the whole catalog: the ingredients table
// is small by design and the frontend paginates client-side.
type ListFilter struct {
	Name string
	Like string
}

// IngredientPatch is the body of PATCH /api/ingredients/{id}: a pointer per
// field so an absent field can be told apart from a zero value.
type IngredientPatch struct {
	Name   *string  `json:"name,omitempty"`
	Stock  *float64 `json:"stock,omitempty"`
	UnitID *int     `json:"unitId,omitempty"`
}

// StockInput is the body of POST /api/ingredients/{id}/stock: how much
// stock to add, measured in UnitID. UnitID is optional — when absent the
// quantity arrives in the ingredient's own unit. The service converts it to
// the ingredient's unit before it is summed, so adding 2 kg on a
// gram-measured ingredient becomes +2000.
type StockInput struct {
	Quantity float64 `json:"quantity"`
	UnitID   int     `json:"unitId,omitempty"`
}
