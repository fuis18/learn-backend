package admin

import (
	"net/http"
	"strconv"

	"offline-first/internal/platform/httpx"
)

// Handler exposes the admin endpoints. It is a thin wiring layer on top of
// the service; every rule lives in the service.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// ListReportedSales answers GET /api/admin/sale-reports with the review
// queue: every reported sale (reason + status), newest report first.
func (h *Handler) ListReportedSales(w http.ResponseWriter, r *http.Request) {
	reports, err := h.svc.ListReportedSales(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, reports)
}

// ApproveReport answers POST /api/admin/sale-reports/{id}/approve → 204.
func (h *Handler) ApproveReport(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.ApproveReport(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// CancelReport answers DELETE /api/admin/sale-reports/{id} → 204.
func (h *Handler) CancelReport(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.CancelReport(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListSuppliers answers GET /api/admin/suppliers.
func (h *Handler) ListSuppliers(w http.ResponseWriter, r *http.Request) {
	suppliers, err := h.svc.ListSuppliers(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, suppliers)
}

// GetSupplier answers GET /api/admin/suppliers/{id} with the row and its
// inventory item count.
func (h *Handler) GetSupplier(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	supplier, err := h.svc.GetSupplier(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, supplier)
}

// CreateSupplier answers POST /api/admin/suppliers.
func (h *Handler) CreateSupplier(w http.ResponseWriter, r *http.Request) {
	var in SupplierInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	supplier, err := h.svc.CreateSupplier(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/admin/suppliers/"+strconv.FormatInt(supplier.ID, 10))
	httpx.WriteJSON(w, http.StatusCreated, supplier)
}

// UpdateSupplier answers PATCH /api/admin/suppliers/{id} with the row
// after a full edit (the form sends every field).
func (h *Handler) UpdateSupplier(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in SupplierInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	supplier, err := h.svc.UpdateSupplier(r.Context(), id, in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, supplier)
}

// DeleteSupplier answers DELETE /api/admin/suppliers/{id} → 204.
func (h *Handler) DeleteSupplier(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.DeleteSupplier(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
