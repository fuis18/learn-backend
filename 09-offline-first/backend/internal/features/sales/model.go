// Package sales implements the sales slice end to end: model, repository
// (pgx/SQL), service (business rules) and handler (HTTP).
//
// The three layers live as files in this package and are wired in that
// order: handler → service → repository. Only repository.go may import
// pgx; only handler.go may import net/http.
package sales

// Sale is a sale header. Date is serialized as "YYYY-MM-DDTHH:MM:SS" in UTC
// without a timezone suffix, matching what the frontend expects (it appends
// "Z" itself and converts to the local timezone).
type Sale struct {
	ID    int     `json:"id"`
	Date  string  `json:"date"`
	Total float64 `json:"total"`
}

// SaleItem is a sale line joined with its product (name/code come from the
// products table via JOIN). Quantity is a non-negative integer (0 allowed).
type SaleItem struct {
	ID          int     `json:"id"`
	SaleID      int     `json:"sale_id"`
	ProductID   int     `json:"product_id"`
	Quantity    int     `json:"quantity"`
	PriceAtSale float64 `json:"price_at_sale"`
	Name        string  `json:"name"`
	Code        string  `json:"code"`
}

// SaleReport flags a sale as reported, with the reason, timestamp and
// review status (pending until an admin approves it).
type SaleReport struct {
	ID         int    `json:"id"`
	SaleID     int    `json:"sale_id"`
	Reason     string `json:"reason"`
	Status     string `json:"status"`
	ReportedAt string `json:"reported_at"`
}

// CreateSale is the body of POST /api/sales: a total and its line items.
// The total is recomputed server-side from the items.
type CreateSale struct {
	Total float64          `json:"total"`
	Items []CreateSaleItem `json:"items"`
}

// CreateSaleItem is one line of a new sale. Quantity must be a non-negative
// integer (0 allowed); price is the unit price at the time of sale.
type CreateSaleItem struct {
	ProductID int     `json:"product_id"`
	Quantity  int     `json:"quantity"`
	Price     float64 `json:"price"`
}

// CreateSaleReport is the body of POST /api/sales/{id}/report.
type CreateSaleReport struct {
	Reason string `json:"reason"`
}

// SalesListResponse answers GET /api/sales in a single round trip:
// the requested page plus count, total and reported ids for the same filter.
type SalesListResponse struct {
	Items       []Sale  `json:"items"`
	Count       int     `json:"count"`
	Total       float64 `json:"total"`
	ReportedIDs []int   `json:"reportedIds"`
}

// SalesExport answers GET /api/sales/export: every sale and every sale item
// matching the filter, without pagination (used by CSV/Excel export).
type SalesExport struct {
	Sales []Sale     `json:"sales"`
	Items []SaleItem `json:"items"`
}

// ListParams is the raw query string of GET /api/sales and
// GET /api/sales/export: the handler copies it verbatim (every value stays a
// string) and the service validates it. Keeping the two apart means the
// validation rules are testable without an *http.Request.
type ListParams struct {
	From, To         string
	TimeFrom, TimeTo string
	Limit, Offset    string
}

// ListFilter is the validated form of ListParams, the one the repository
// accepts: dates and times are known-good and limit/offset are already
// parsed and defaulted. Export ignores Limit/Offset (it has no pagination).
type ListFilter struct {
	From, To         string
	TimeFrom, TimeTo string
	Limit, Offset    int
}
