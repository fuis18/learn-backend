package admin

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"offline-first/internal/platform/apperr"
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

// CreateSupplier answers POST /api/admin/suppliers. A body with a top-level
// "values" field is a batch import (200 with the counts); any other body is
// one supplier (201 with the persisted row and a Location header).
func (h *Handler) CreateSupplier(w http.ResponseWriter, r *http.Request) {
	if r.Body == nil {
		httpx.WriteError(w, r, apperr.Invalid("invalid JSON body: empty body"))
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		httpx.WriteError(w, r, apperr.Invalid("invalid JSON body: "+err.Error()))
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	if hasValues(body) {
		h.ImportSuppliers(w, r)
		return
	}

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

// hasValues reports whether the JSON object carries a top-level "values"
// field, which marks POST /api/admin/suppliers as a batch import.
func hasValues(body []byte) bool {
	var probe map[string]json.RawMessage
	if json.Unmarshal(body, &probe) != nil {
		return false
	}
	_, ok := probe["values"]
	return ok
}

// ImportSuppliers answers the import body of POST /api/admin/suppliers with
// the counts of the whole batch (200, not 201: it is an operation over many
// rows, not one).
func (h *Handler) ImportSuppliers(w http.ResponseWriter, r *http.Request) {
	var req SupplierImportRequest
	if err := httpx.ReadJSON(r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	result, err := h.svc.ImportSuppliers(r.Context(), req.Values)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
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
