// Package product implements the products slice end to end: model,
// repository (pgx/SQL), service (business rules) and handler (HTTP).
//
// The three layers live as files in this package and are wired in that
// order: handler → service → repository. Only repository.go may import
// pgx; only handler.go may import net/http.
package product

// Product is a catalog item. Code is the barcode: digits only, generated
// by the database sequence when the client does not send one. Stock is how
// many units are available to sell (the database defaults it to 0).
type Product struct {
	ID    int     `json:"id"`
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	Stock int     `json:"stock"`
}

// ProductPatch is the body of PATCH /api/products: a pointer per field so
// an absent field can be told apart from a zero value (PATCH sends only
// what changes).
type ProductPatch struct {
	Code  *string  `json:"code,omitempty"`
	Name  *string  `json:"name,omitempty"`
	Price *float64 `json:"price,omitempty"`
	Stock *int     `json:"stock,omitempty"`
}

// ImportItem is one row of the import body of POST /api/products: the parsed
// file row sent in bulk. Stock is a pointer so an absent stock column can be told
// apart from an explicit 0: nil keeps the stock of an existing product
// untouched and starts a new one at the database default (0). An empty
// Code asks the database to generate one, the same as Create.
type ImportItem struct {
	Code  string  `json:"code"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
	Stock *int    `json:"stock,omitempty"`
}

// ImportRequest is the import body of POST /api/products: the rows wrap in
// a "values" object so a single row (the create body) can be told apart
// from a batch without changing the endpoint.
type ImportRequest struct {
	Values []ImportItem `json:"values"`
}

// ImportResult is the answer of an import to POST /api/products: how many
// rows were created, how many existing products changed and how many were
// omitted because the stored row already matched the file.
type ImportResult struct {
	Imported int `json:"imported"`
	Updated  int `json:"updated"`
	Skipped  int `json:"skipped"`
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
