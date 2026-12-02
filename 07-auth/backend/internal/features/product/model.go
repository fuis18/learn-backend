// Package product implements the products slice end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// The three layers live as files in this package and are wired in that
// order: handler → service → repository. Only repository.go may import
// pgx; only handler.go may import net/http.
package product

// Product is a catalog item. Code is the barcode: digits only, generated
// by the database sequence when the client does not send one.
type Product struct {
	ID    int     `json:"id"`
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

// ProductPatch is the body of PATCH /api/products: a pointer per field so
// an absent field can be told apart from a zero value (PATCH sends only
// what changes).
type ProductPatch struct {
	Code  *string  `json:"code,omitempty"`
	Name  *string  `json:"name,omitempty"`
	Price *float64 `json:"price,omitempty"`
}

// ListFilter is the lookup input of GET /api/products. The handler fills it
// straight from the query string (raw values), the service validates it and
// the repository turns it into SQL:
//
//	Code != ""  → exact match on code (digits only, validated by the service)
//	Name != ""  → exact match on name (case-insensitive)
//	Like != ""  → name contains "like" (LIKE, capped at searchLimit rows)
//
// With every field empty it selects the whole list: the products table
// paginates client-side, so the list is small by design.
type ListFilter struct {
	Code string
	Name string
	Like string
}
