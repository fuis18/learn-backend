// Package inventory implements the inventory slice end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// The three layers live as files in this package and are wired in that
// order: handler → service → repository. Only repository.go may import
// pgx; only handler.go may import net/http.
package inventory

// UnitRef is the unit embedded in an inventory response. It is a small copy
// of the unit catalog fields rather than an import of the unit feature: the
// vertical slices stay independent and inventory only needs what it shows.
type UnitRef struct {
	ID             int     `json:"id"`
	Name           string  `json:"name"`
	Abbreviation   string  `json:"abbreviation"`
	BaseMultiplier float64 `json:"baseMultiplier"`
	UnitType       string  `json:"unitType"`
}

// IngredientRef is the ingredient embedded in an inventory response.
type IngredientRef struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Inventory is a purchase presentation of an ingredient. Price is the price
// of the package and PackageQuantity is how much of the ingredient the
// package contains (in Unit). Name is not stored: it is derived from the
// ingredient and the package ("Rice — 5 kg") so the UI and the exports keep
// a label to show. Stock is not here either, it lives on the ingredient.
type Inventory struct {
	ID              int           `json:"id"`
	Name            string        `json:"name"`
	Price           float64       `json:"price"`
	IngredientID    int           `json:"ingredientId"`
	Ingredient      IngredientRef `json:"ingredient"`
	PackageQuantity float64       `json:"packageQuantity"`
	UnitID          int           `json:"unitId"`
	Unit            UnitRef       `json:"unit"`
}

// InventoryInput is the body of POST /api/inventory. UnitID is optional for
// backward compatibility: the service falls back to the ingredient's unit.
// There is no name and no stock: a presentation is identified by its
// ingredient and its package.
type InventoryInput struct {
	Price           float64 `json:"price"`
	IngredientID    int     `json:"ingredientId"`
	PackageQuantity float64 `json:"packageQuantity"`
	UnitID          int     `json:"unitId,omitempty"`
}

// InventoryPatch is the body of PATCH /api/inventory: a pointer per field so
// an absent field can be told apart from a zero value (PATCH sends only
// what changes).
type InventoryPatch struct {
	Price           *float64 `json:"price,omitempty"`
	IngredientID    *int     `json:"ingredientId,omitempty"`
	PackageQuantity *float64 `json:"packageQuantity,omitempty"`
	UnitID          *int     `json:"unitId,omitempty"`
}

// ListFilter is the lookup input of GET /api/inventory. The handler fills it
// straight from the query string, the service passes it through and the
// repository turns it into SQL:
//
//	Like != ""         → ingredient name contains "like" (ILIKE, capped at searchLimit rows)
//	IngredientID > 0   → only the presentations of that ingredient
//
// With both empty it returns the whole catalog: the inventory page lists all
// presentations, while the product bundle combobox uses ?like= to pick a pack
// and the ingredients accordion uses ?ingredientId= to load one row on demand.
type ListFilter struct {
	Like         string
	IngredientID int
}
