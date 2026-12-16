// Package product implements the products slice end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// A product is a bundle (package): a header (code + name) plus a list of
// items, each pointing to a recipe (a plate) or an ingredient (a raw item
// sold as is). The product price is stored: it is a denormalized cache of
// the sum of (unit price × quantity) of its items, refreshed in the same
// transaction as every write that can change it (see platform/price). The
// registry and sales slices keep working unchanged because the product
// still exposes code, name and price.
package product

// Product is a sellable bundle. Price is the cached cost of its items: each
// recipe line contributes recipe.total_price × quantity and each ingredient
// line contributes the cheapest price per base unit × quantity.
type Product struct {
        ID    int           `json:"id"`
        Code  string        `json:"code"`
        Name  string        `json:"name"`
        Items []ProductItem `json:"items"`
        Price float64       `json:"price"`
}

// ProductItem is one line of a bundle. Exactly one of RecipeID /
// IngredientID is set, decided by LineType. UnitPrice is recipe.total_price
// or the ingredient price per base unit; LineTotal is UnitPrice × Quantity.
// Both are computed by the repository so the service never recomputes
// them.
type ProductItem struct {
        ID             int     `json:"id"`
        LineType       string  `json:"lineType"`
        RecipeID       int     `json:"recipeId"`
        RecipeName     string  `json:"recipeName,omitempty"`
        IngredientID   int     `json:"ingredientId"`
        IngredientName string  `json:"ingredientName,omitempty"`
        Quantity       float64 `json:"quantity"`
        UnitPrice      float64 `json:"unitPrice"`
        LineTotal      float64 `json:"lineTotal"`
}

// ProductItemInput is one line of a create/update body. The service validates
// that LineType is recipe or ingredient and that the matching id is set and
// points to an existing row.
type ProductItemInput struct {
        LineType     string  `json:"lineType"`
        RecipeID     int     `json:"recipeId"`
        IngredientID int     `json:"ingredientId"`
        Quantity     float64 `json:"quantity"`
}

// ProductInput is the body of POST /api/products.
type ProductInput struct {
        Code  string             `json:"code"`
        Name  string             `json:"name"`
        Items []ProductItemInput `json:"items"`
}

// ProductUpdate is the body of PATCH /api/products/{id}. Code is immutable:
// it is generated once and never changed. Name and items are replaced
// wholesale (the same whole-replace contract recipes use for their lines).
type ProductUpdate struct {
        Name  string             `json:"name"`
        Items []ProductItemInput `json:"items"`
}

// ListFilter is the lookup input of GET /api/products. The handler fills it
// straight from the query string (raw values), the service validates it and
// the repository turns it into SQL:
//
//      Code != ""  → exact match on code (digits only, validated by the service)
//      Name != ""  → exact match on name (case-insensitive)
//      Like != ""  → name contains "like" (LIKE, capped at searchLimit rows)
//
// With every field empty it selects the whole list: the products table
// paginates client-side, so the list is small by design. The registry uses
// ?like= and ?name= to resolve a product by what the cashier types.
type ListFilter struct {
        Code string
        Name string
        Like string
}
