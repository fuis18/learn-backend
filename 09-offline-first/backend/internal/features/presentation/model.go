// Package presentation implements the supplier presentation slice end to
// end: model, repository (pgx/SQL), service (business rules) and handler
// (HTTP).
//
// A presentation is what a supplier sells of an ingredient: how much of it
// a package contains (PackageQuantity, in Unit) and the Price of that
// package. It is an offer, not stock: what the pantry actually holds lives
// in the inventory slice. Recipe and product lines cost their ingredients
// through these presentations (see best_presentation_line_cost in
// migration 004).
//
// The CRUD is served under /api/admin/presentations (the admin subdomain
// manages it next to the suppliers table), but the package itself is a
// plain vertical slice like ingredient or inventory.
package presentation

// UnitRef is the unit embedded in a presentation response. It is a small
// copy of the unit catalog fields rather than an import of the unit feature:
// the vertical slices stay independent and presentation only needs what it
// shows.
type UnitRef struct {
	ID             int     `json:"id"`
	Name           string  `json:"name"`
	Abbreviation   string  `json:"abbreviation"`
	BaseMultiplier float64 `json:"baseMultiplier"`
	UnitType       string  `json:"unitType"`
}

// IngredientRef is the ingredient embedded in a presentation response.
type IngredientRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// SupplierRef is the supplier the presentation belongs to.
type SupplierRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Presentation is one supplier offering: the ingredient, the package size
// (in Unit, compatible with the ingredient's unit type) and the package
// price. The unit price per base unit is derived in SQL on every read so
// the rows the admin compares are always current.
type Presentation struct {
	ID               int           `json:"id"`
	SupplierID       int64         `json:"supplierId"`
	Supplier         SupplierRef   `json:"supplier"`
	IngredientID     int           `json:"ingredientId"`
	Ingredient       IngredientRef `json:"ingredient"`
	PackageQuantity  float64       `json:"packageQuantity"`
	UnitID           int           `json:"unitId"`
	Unit             UnitRef       `json:"unit"`
	Price            float64       `json:"price"`
	PricePerBaseUnit float64       `json:"pricePerBaseUnit"`
}

// PresentationInput is the body of POST /api/admin/presentations. UnitID is
// optional: the service falls back to the ingredient's own unit when no
// unit is sent.
type PresentationInput struct {
	SupplierID      int64   `json:"supplierId"`
	IngredientID    int     `json:"ingredientId"`
	PackageQuantity float64 `json:"packageQuantity"`
	UnitID          int     `json:"unitId,omitempty"`
	Price           float64 `json:"price"`
}

// PresentationPatch is the body of PATCH /api/admin/presentations/{id}: a
// pointer per field so an absent field can be told apart from a zero value.
type PresentationPatch struct {
	SupplierID      *int64   `json:"supplierId,omitempty"`
	IngredientID    *int     `json:"ingredientId,omitempty"`
	PackageQuantity *float64 `json:"packageQuantity,omitempty"`
	UnitID          *int     `json:"unitId,omitempty"`
	Price           *float64 `json:"price,omitempty"`
}

// ListFilter is the lookup input of GET /api/admin/presentations. The
// handler fills it straight from the query string, the service passes it
// through and the repository turns it into SQL:
//
//	IngredientID > 0 → only the presentations of that ingredient
//	Like != ""        → ingredient or supplier name contains "like" (ILIKE,
//	                     capped at searchLimit rows)
//
// With every field empty it returns the whole catalog: the admin page lists
// all presentations.
type ListFilter struct {
	IngredientID int
	Like         string
}
