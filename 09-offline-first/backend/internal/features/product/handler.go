package product

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"offline-first/internal/platform/apperr"
	"offline-first/internal/platform/httpx"
)

// Handler exposes the products endpoints. It is the only file of the slice
// that imports net/http: it reads the request (query string, path parameter,
// JSON body), delegates to the service with a context and writes the answer
// through httpx. No SQL, no pgconn, no business rule lives here.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List answers GET /api/products. It only forwards the raw lookups: the
// service validates them. The registry uses ?like= and ?name= to resolve a
// product by what the cashier types.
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

// Create answers POST /api/products. A body with a top-level "values"
// field is a batch import (200 with the counts); any other body is one
// product (201 with the persisted row and a Location header).
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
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
		h.Import(w, r)
		return
	}

	var in ProductInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	created, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/products/"+strconv.Itoa(created.ID))
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// hasValues reports whether the JSON object carries a top-level "values"
// field, which marks POST /api/products as a batch import.
func hasValues(body []byte) bool {
	var probe map[string]json.RawMessage
	if json.Unmarshal(body, &probe) != nil {
		return false
	}
	_, ok := probe["values"]
	return ok
}

// Update answers PATCH /api/products/{id} with the bundle after the replace.
// Code is immutable; name and items are replaced wholesale.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in ProductUpdate
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	p, err := h.svc.Update(r.Context(), id, in)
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

// Import answers the import body of POST /api/products with the counts of
// the whole batch (200, not 201: it is an operation over many rows, not one).
func (h *Handler) Import(w http.ResponseWriter, r *http.Request) {
	var req ImportRequest
	if err := httpx.ReadJSON(r, &req); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	result, err := h.svc.Import(r.Context(), req.Values)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}
