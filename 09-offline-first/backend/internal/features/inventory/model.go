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

// SupplierRef is the optional supplier embedded in an inventory response
// (nil when the presentation has no supplier linked).
type SupplierRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Inventory is a purchase presentation of an ingredient. Price is the price
// of the package, PackageQuantity is how much of the ingredient the package
// contains (in Unit) and Stock is the number of packages available.
// SupplierID is optional: NULL means no supplier is linked.
type Inventory struct {
	ID              int           `json:"id"`
	Name            string        `json:"name"`
	Price           float64       `json:"price"`
	Stock           int           `json:"stock"`
	IngredientID    int           `json:"ingredientId"`
	Ingredient      IngredientRef `json:"ingredient"`
	PackageQuantity float64       `json:"packageQuantity"`
	UnitID          int           `json:"unitId"`
	Unit            UnitRef       `json:"unit"`
	SupplierID      *int64        `json:"supplierId"`
	Supplier        *SupplierRef  `json:"supplier"`
}

// InventoryInput is the body of POST /api/inventory. UnitID and SupplierID
// are optional: the service falls back to the ingredient's unit when no
// unit is sent, and a missing/zero supplier links nothing.
type InventoryInput struct {
	Name            string  `json:"name"`
	Price           float64 `json:"price"`
	Stock           int     `json:"stock"`
	IngredientID    int     `json:"ingredientId"`
	PackageQuantity float64 `json:"packageQuantity"`
	UnitID          int     `json:"unitId,omitempty"`
	SupplierID      *int64  `json:"supplierId,omitempty"`
}

// InventoryPatch is the body of PATCH /api/inventory: a pointer per field so
// an absent field can be told apart from a zero value (PATCH sends only
// what changes). SupplierID: nil = not sent, 0 = clear the link, >0 = set it.
type InventoryPatch struct {
	Name            *string  `json:"name,omitempty"`
	Price           *float64 `json:"price,omitempty"`
	Stock           *int     `json:"stock,omitempty"`
	IngredientID    *int     `json:"ingredientId,omitempty"`
	PackageQuantity *float64 `json:"packageQuantity,omitempty"`
	UnitID          *int     `json:"unitId,omitempty"`
	SupplierID      *int64   `json:"supplierId,omitempty"`
}

// ListFilter is the lookup input of GET /api/inventory. The handler fills it
// straight from the query string, the service passes it through and the
// repository turns it into SQL:
//
//	Like != ""  → name contains "like" (ILIKE, capped at searchLimit rows)
//
// With Like empty it returns the whole catalog: the inventory page lists all
// presentations, while the product bundle combobox uses ?like= to pick a pack.
type ListFilter struct {
	Like string
}
