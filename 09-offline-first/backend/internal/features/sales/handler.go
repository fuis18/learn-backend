package sales

import (
	"net/http"
	"strconv"

	"offline-first/internal/platform/httpx"
)

// Handler exposes the sales endpoints. It is the only file of the slice that
// imports net/http: it reads the request (query string, path parameter, JSON
// body), delegates to the service with a context and writes the answer
// through httpx. No SQL, no pgconn, no business rule lives here.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List answers GET /api/sales. The query values are copied verbatim: the
// service is the one that validates them.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	resp, err := h.svc.List(r.Context(), listParams(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, resp)
}

// Export answers GET /api/sales/export with every sale and every sale item
// matching the filter (no pagination), so CSV/Excel export needs a single
// request instead of two.
func (h *Handler) Export(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Export(r.Context(), listParams(r))
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Items answers GET /api/sales/{id}/items.
func (h *Handler) Items(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	items, err := h.svc.Items(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items)
}

// Create answers POST /api/sales → 201 with the stored sale and a Location
// header.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var input CreateSale
	if err := httpx.ReadJSON(r, &input); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	sale, err := h.svc.Create(r.Context(), input)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/sales/"+strconv.Itoa(sale.ID))
	httpx.WriteJSON(w, http.StatusCreated, sale)
}

// CreateReport answers POST /api/sales/{id}/report → 201 with the stored
// report.
func (h *Handler) CreateReport(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var input CreateSaleReport
	if err := httpx.ReadJSON(r, &input); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	report, err := h.svc.CreateReport(r.Context(), id, input.Reason)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, report)
}

// GetReport answers GET /api/sales/{id}/report → 200 with the stored
// report, 404 when the sale has none.
func (h *Handler) GetReport(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	report, err := h.svc.GetReport(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, report)
}

// DeleteReport answers DELETE /api/sales/{id}/report → 204, cancelling the
// report; 404 when there is none to cancel.
func (h *Handler) DeleteReport(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.DeleteReport(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Delete answers DELETE /api/sales/{id} → 204.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	if err := h.svc.Delete(r.Context(), id); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// listParams copies the query string of a sales listing into the raw DTO
// the service validates.
func listParams(r *http.Request) ListParams {
	q := r.URL.Query()
	return ListParams{
		From:     q.Get("from"),
		To:       q.Get("to"),
		TimeFrom: q.Get("timeFrom"),
		TimeTo:   q.Get("timeTo"),
		Limit:    q.Get("limit"),
		Offset:   q.Get("offset"),
	}
}
