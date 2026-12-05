// Package inventory implements the inventory slice end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// An inventory row is a named stock of one ingredient. The accumulated
// quantity is always expressed in the ingredient's own unit: stock is added
// through POST /api/inventory/{id}/stock with a quantity in any unit
// compatible with the ingredient's unit type, converted to the ingredient's
// unit before being summed (2 kg on a gram-measured ingredient becomes
// +2000). That accumulated number is the "Quantity / unit" the inventory
// page shows.
//
// Purchase presentations (package, supplier, package price, packages) do
// not live here: they are what suppliers sell, so they moved to the
// presentation slice (/api/admin/presentations). The quote endpoint of this
// slice (GET /api/inventory/quote) answers "who would sell me this much of
// this ingredient, and for how much" by reading those presentations.
//
// The three layers live as files in this package and are wired in that
// order: handler → service → repository. Only repository.go may import
// pgx; only handler.go may import net/http.
package inventory

// UnitRef is the unit embedded in an inventory response: the ingredient's
// own unit (the pair quantity/unit the page shows). It is a small copy of
// the unit catalog fields rather than an import of the unit feature: the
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

// Inventory is one stock row: a name, the ingredient it holds and the
// accumulated quantity in the ingredient's unit. Unit is the ingredient's
// own unit, joined on every read so the client never has to resolve it.
type Inventory struct {
	ID            int           `json:"id"`
	Name          string        `json:"name"`
	IngredientID  int           `json:"ingredientId"`
	Ingredient    IngredientRef `json:"ingredient"`
	Quantity      float64       `json:"quantity"`
	UnitID        int           `json:"unitId"`
	Unit          UnitRef       `json:"unit"`
}

// InventoryInput is the body of POST /api/inventory: the stock row plus an
// optional opening quantity. Quantity is measured in UnitID, which is also
// optional — the service falls back to the ingredient's own unit when no
// unit is sent (the common case: 500 g of flour on a gram-measured
// ingredient).
type InventoryInput struct {
	Name         string  `json:"name"`
	IngredientID int     `json:"ingredientId"`
	Quantity     float64 `json:"quantity"`
	UnitID       int     `json:"unitId,omitempty"`
}

// InventoryPatch is the body of PATCH /api/inventory: a pointer per field
// so an absent field can be told apart from a zero value. Quantity here is
// in the ingredient's own unit (a manual correction of the accumulated
// stock).
type InventoryPatch struct {
	Name         *string  `json:"name,omitempty"`
	IngredientID *int     `json:"ingredientId,omitempty"`
	Quantity     *float64 `json:"quantity,omitempty"`
}

// StockInput is the body of POST /api/inventory/{id}/stock: how much stock
// to add, measured in UnitID. UnitID is optional — when absent the
// quantity arrives in the ingredient's own unit.
type StockInput struct {
	Quantity float64 `json:"quantity"`
	UnitID   int     `json:"unitId,omitempty"`
}

// QuoteCandidate is one presentation evaluated by the quote: how many
// packages buying the desired quantity would take, what that costs, how
// much arrives (Amount, in the ingredient's unit) and what is left over.
//
// Score balances the two things the buyer cares about: the total price and
// the leftover. It is total + leftoverValue, where leftoverValue is the
// leftover priced at that presentation's unit price — an offer that ships
// a lot of extra stock is penalized by the value it makes the buyer pay for
// nothing. Lowest score wins.
type QuoteCandidate struct {
	ID             int         `json:"id"`
	Supplier       SupplierRef `json:"supplier"`
	PackageQuantity float64    `json:"packageQuantity"`
	Unit           string      `json:"unit"`
	Price          float64     `json:"price"`
	Packages       int         `json:"packages"`
	Amount         float64     `json:"amount"`
	Total          float64     `json:"total"`
	Leftover       float64     `json:"leftover"`
	LeftoverValue  float64     `json:"leftoverValue"`
	Score          float64     `json:"score"`
	Best           bool        `json:"best"`
}

// SupplierRef is the supplier of a quoted presentation.
type SupplierRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Quote is the answer of GET /api/inventory/quote: the ingredient, the
// needed quantity (in the ingredient's unit) and every presentation that
// can supply it, ordered by score.
type Quote struct {
	IngredientID   int              `json:"ingredientId"`
	IngredientName string           `json:"ingredientName"`
	Needed         float64          `json:"needed"`
	Unit           string           `json:"unit"`
	Candidates     []QuoteCandidate `json:"candidates"`
}

// ListFilter is the lookup input of GET /api/inventory. The handler fills it
// straight from the query string, the service passes it through and the
// repository turns it into SQL:
//
//	Like != ""  → name contains "like" (ILIKE, capped at searchLimit rows)
//
// With Like empty it returns the whole catalog: the inventory page lists all
// stock rows.
type ListFilter struct {
	Like string
}
