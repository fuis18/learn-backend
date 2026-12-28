// Package admin exposes the admin-only resources served under
// /api/admin/* on the admin subdomain.
//
// Sale reports are the admin review queue: sales flagged from the sales
// subdomain land here with their reason and status (pending → approved),
// and the admin can approve or cancel them. Suppliers are a small CRUD
// whose rows sell inventory packages (inventory.supplier_id, ON DELETE
// CASCADE).
package admin

// Review states of a sale report (sale_reports.status).
const (
	ReportStatusPending  = "pending"
	ReportStatusApproved = "approved"
)

// Supplier is the public representation of a row in the suppliers table.
type Supplier struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	ContactEmail string `json:"contact_email"`
	Phone        string `json:"phone"`
}

// SupplierInput is the body of POST /api/admin/suppliers and
// PATCH /api/admin/suppliers/{id} (for PATCH, absent fields are ignored).
type SupplierInput struct {
	Name         string `json:"name"`
	ContactEmail string `json:"contact_email"`
	Phone        string `json:"phone"`
}

// SupplierDetail answers GET /api/admin/suppliers/{id}: the row plus how
// many inventory packages the supplier sells.
type SupplierDetail struct {
	Supplier
	ItemCount int `json:"itemCount"`
}

// SupplierOfferInput is one purchase offer nested in a supplier import row.
type SupplierOfferInput struct {
	IngredientID    int     `json:"ingredientId"`
	PackageQuantity float64 `json:"packageQuantity"`
	UnitID          int     `json:"unitId,omitempty"`
	Price           float64 `json:"price"`
}

// SupplierImportItem is one row of the import body of POST
// /api/admin/suppliers. With ID set it targets an existing supplier and only
// adds its offers; otherwise it creates the supplier and its offers.
type SupplierImportItem struct {
	ID           int64                `json:"id,omitempty"`
	Name         string               `json:"name"`
	ContactEmail string               `json:"contact_email"`
	Phone        string               `json:"phone"`
	Offers       []SupplierOfferInput `json:"offers,omitempty"`
}

// SupplierImportRequest is the import body of POST /api/admin/suppliers: the
// rows wrap in a "values" field so a single row (the create body) can be
// told apart from a batch without changing the endpoint.
type SupplierImportRequest struct {
	Values []SupplierImportItem `json:"values"`
}

// SupplierImportResult reports how many rows a bulk import created or skipped.
type SupplierImportResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// SaleReportItem is one row of the admin review queue (GET
// /api/admin/sale-reports): the reported sale, why it was reported and
// whether the report is still pending or already approved. Date and
// ReportedAt are UTC without a timezone suffix (the frontend appends "Z"
// itself and converts to the local timezone).
type SaleReportItem struct {
	SaleID     int     `json:"saleId"`
	Date       string  `json:"date"`
	Total      float64 `json:"total"`
	Reason     string  `json:"reason"`
	Status     string  `json:"status"`
	ReportedAt string  `json:"reportedAt"`
}
