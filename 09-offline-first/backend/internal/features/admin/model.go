// Package admin exposes the admin-only resources served under
// /api/admin/* on the admin subdomain.
//
// Sale reports are the admin review queue: sales flagged from the sales
// subdomain land here with their reason and status (pending → approved),
// and the admin can approve or cancel them. Suppliers are a small CRUD
// whose rows can be linked to inventory presentations
// (inventory.supplier_id).
package admin

import "time"

// Review states of a sale report (sale_reports.status).
const (
	ReportStatusPending  = "pending"
	ReportStatusApproved = "approved"
)

// Supplier is the public representation of a row in the suppliers table.
type Supplier struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	ContactEmail string    `json:"contact_email"`
	Phone        string    `json:"phone"`
	CreatedAt    time.Time `json:"created_at"`
}

// SupplierInput is the body of POST /api/admin/suppliers and
// PATCH /api/admin/suppliers/{id} (for PATCH, absent fields are ignored).
type SupplierInput struct {
	Name         string `json:"name"`
	ContactEmail string `json:"contact_email"`
	Phone        string `json:"phone"`
}

// SupplierDetail answers GET /api/admin/suppliers/{id}: the row plus how
// many inventory presentations currently reference it.
type SupplierDetail struct {
	Supplier
	ItemCount int `json:"itemCount"`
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
