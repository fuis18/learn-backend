// Package ingredient implements the ingredient catalog end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// An ingredient is the canonical item a recipe points to (for example
// "Harina"). Its price is not stored: it is derived from the inventory
// presentations that contain the ingredient, taking the cheapest price per
// base unit of the ingredient's unit type.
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

// Ingredient is one row of the ingredient catalog. PricePerUnit is derived
// from inventory: the cheapest presentation converted to the ingredient's
// own unit.
type Ingredient struct {
        ID                int     `json:"id"`
        Name              string  `json:"name"`
        UnitID            int     `json:"unitId"`
        Unit              UnitRef `json:"unit"`
        PricePerUnit      float64 `json:"pricePerUnit"`
        PresentationCount int     `json:"presentationCount"`
}

// IngredientInput is the body of POST /api/ingredients.
type IngredientInput struct {
        Name   string `json:"name"`
        UnitID int    `json:"unitId"`
}

// ListFilter is the lookup input of GET /api/ingredients. The handler fills
// it straight from the query string (raw value), the service owns it and
// the repository turns it into SQL:
//
//      Like != ""  → name contains "like" (ILIKE, capped at searchLimit rows)
//
// With Like empty it selects the whole catalog: the ingredients table is
// small by design and the frontend paginates client-side.
type ListFilter struct {
        Like string
}

// IngredientPatch is the body of PATCH /api/ingredients/{id}: a pointer per
// field so an absent field can be told apart from a zero value.
type IngredientPatch struct {
        Name   *string `json:"name,omitempty"`
        UnitID *int    `json:"unitId,omitempty"`
}
