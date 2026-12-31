// Package inventory implements the inventory slice end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// An inventory row is a purchase offer of an ingredient: how much of
// it a package contains (package_quantity, in any unit compatible with the
// ingredient's unit type), the price of that package and the supplier that
// sells it. It has no name and no stock of its own: the label the UI and
// the exports show is derived from the ingredient and the package ("Rice —
// 5 kg"), and the accumulated stock lives on the ingredient (in its base
// unit) — see platform/stock, which spends it when a sale goes out.
//
// The supplier is mandatory: an offer nobody sells is not an offer. That is
// also what the quote endpoint (GET /api/inventory/quote) compares — every
// offer of an ingredient for the quantity the buyer needs.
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

// SupplierRef is the supplier embedded in an inventory response: the offer
// is always read next to the company that makes it.
type SupplierRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Inventory is a purchase offer of an ingredient. Price is the price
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
	SupplierID      int64         `json:"supplierId"`
	Supplier        SupplierRef   `json:"supplier"`
	PackageQuantity float64       `json:"packageQuantity"`
	UnitID          int           `json:"unitId"`
	Unit            UnitRef       `json:"unit"`
}

// InventoryInput is the body of POST /api/inventory. UnitID is optional for
// backward compatibility: the service falls back to the ingredient's unit.
// There is no name and no stock: a offer is identified by its
// ingredient and its package. SupplierID is required.
type InventoryInput struct {
	Price           float64 `json:"price"`
	IngredientID    int     `json:"ingredientId"`
	SupplierID      int64   `json:"supplierId"`
	PackageQuantity float64 `json:"packageQuantity"`
	UnitID          int     `json:"unitId,omitempty"`
}

// InventoryPatch is the body of PATCH /api/inventory: a pointer per field so
// an absent field can be told apart from a zero value (PATCH sends only
// what changes).
type InventoryPatch struct {
	Price           *float64 `json:"price,omitempty"`
	IngredientID    *int     `json:"ingredientId,omitempty"`
	SupplierID      *int64   `json:"supplierId,omitempty"`
	PackageQuantity *float64 `json:"packageQuantity,omitempty"`
	UnitID          *int     `json:"unitId,omitempty"`
}

// QuoteCandidate is one offer evaluated by the quote: how many packages
// buying the desired quantity would take, what that costs, how much arrives
// (Amount, in the ingredient's unit) and what is left over.
//
// Score balances the two things the buyer cares about: the total price and
// the leftover. It is total + leftoverValue, where leftoverValue is the
// leftover priced at that offer's unit price — an offer that ships a lot of
// extra stock is penalized by the value it makes the buyer pay for nothing.
// Lowest score wins.
type QuoteCandidate struct {
	ID              int         `json:"id"`
	Supplier        SupplierRef `json:"supplier"`
	PackageQuantity float64     `json:"packageQuantity"`
	Unit            string      `json:"unit"`
	Price           float64     `json:"price"`
	Packages        int         `json:"packages"`
	Amount          float64     `json:"amount"`
	Total           float64     `json:"total"`
	Leftover        float64     `json:"leftover"`
	LeftoverValue   float64     `json:"leftoverValue"`
	Score           float64     `json:"score"`
	Best            bool        `json:"best"`
}

// Quote is the answer of GET /api/inventory/quote: the ingredient, the
// needed quantity (in the ingredient's unit) and every offer that can
// supply it, ordered by score.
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
//	Like != ""         → ingredient name contains "like" (ILIKE, capped at searchLimit rows)
//	SupplierID != 0    → only the offers of that supplier
//	IngredientID != 0  → only the offers of that ingredient
//
// With all empty it returns the whole catalog (the exports and the data
// backup); each accordion asks for just its row's slice.
type ListFilter struct {
	Like         string
	SupplierID   int64
	IngredientID int
}
