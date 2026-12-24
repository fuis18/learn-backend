package product

import (
	"net/http"
	"strconv"

	"auth/internal/platform/httpx"
)

// Handler exposes the products endpoints. It is the only file of the slice
// that imports net/http: it reads the request (query string, path
// parameter, JSON body), delegates to the service with a context and writes
// the answer through httpx. No SQL, no pgconn, no business rule lives here.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List answers GET /api/products. It only forwards the raw lookups: the
// service decides whether they are valid.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ListFilter{
		Code: q.Get("code"),
		Name: q.Get("name"),
		Like: q.Get("like"),
	}

	products, err := h.svc.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, products)
}

// Get answers GET /api/products/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	p, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

// Create answers POST /api/products → 201 with the persisted row and a
// Location header.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var p Product
	if err := httpx.ReadJSON(r, &p); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	created, err := h.svc.Create(r.Context(), p)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/products/"+strconv.Itoa(created.ID))
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// Import answers POST /api/products/import with the counts of the whole
// batch (200, not 201: it is an operation over many rows, not one row).
func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	var req ImportRequest
	if err := httpx.ReadJSON(r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	result, err := h.svc.Import(r.Context(), req.Items)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

// Update answers PATCH /api/products/{id} with the row after the patch.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var patch ProductPatch
	if err := httpx.ReadJSON(r, &patch); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	p, err := h.svc.Update(r.Context(), id, patch)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

// Delete answers DELETE /api/products/{id} → 204.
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
