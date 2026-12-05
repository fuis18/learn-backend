// Package ingredient implements the ingredient catalog end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// An ingredient is the canonical item a recipe points to (for example
// "Harina"). It carries no price of its own: recipes and product lines
// cost their ingredients through the supplier presentations that sell them
// (see best_presentation_line_cost in migration 004). UnitCost is a
// display helper for that computation — what one unit of the ingredient
// costs through the best presentation — not a stored field.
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

// Ingredient is one row of the ingredient catalog. UnitCost is derived from
// the supplier presentations: the cost of one of the ingredient's own
// units through the best presentation (the products combobox shows it; the
// ingredients page itself lists only name and unit).
type Ingredient struct {
        ID       int     `json:"id"`
        Name     string  `json:"name"`
        UnitID   int     `json:"unitId"`
        Unit     UnitRef `json:"unit"`
        UnitCost float64 `json:"unitCost"`
}

// IngredientInput is the body of POST /api/ingredients.
type IngredientInput struct {
        Name   string `json:"name"`
        UnitID int    `json:"unitId"`
}

// ListFilter is the lookup input of GET /api/ingredients. The handler fills
// it straight from the query string (raw values), the service owns it and
// the repository turns it into SQL:
//
//      Name != ""  → exact match on name (case-insensitive)
//      Like != ""  → name contains "like" (ILIKE, capped at searchLimit rows)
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
        Name   *string `json:"name,omitempty"`
        UnitID *int    `json:"unitId,omitempty"`
}
