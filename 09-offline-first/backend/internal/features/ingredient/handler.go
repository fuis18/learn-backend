package ingredient

import (
	"net/http"
	"strconv"

	"offline-first/internal/platform/httpx"
)

// Handler exposes the ingredient endpoints. It is the only file of the slice
// that imports net/http.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List answers GET /api/ingredients. It only forwards the raw lookups: the
// service decides whether they are valid.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := ListFilter{
		Name: q.Get("name"),
		Like: q.Get("like"),
	}

	ingredients, err := h.svc.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ingredients)
}

// Get answers GET /api/ingredients/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	item, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

// Create answers POST /api/ingredients → 201.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var in IngredientInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	created, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/ingredients/"+strconv.Itoa(created.ID))
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// Update answers PATCH /api/ingredients/{id}.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var patch IngredientPatch
	if err := httpx.ReadJSON(r, &patch); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	updated, err := h.svc.Update(r.Context(), id, patch)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

// AddStock answers POST /api/ingredients/{id}/stock → 200 with the row
// after the addition. The body carries the quantity and the optional unit it
// is measured in (the ingredient's own unit when absent); the service
// converts it to the ingredient's unit and accumulates.
func (h *Handler) AddStock(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in StockInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	updated, err := h.svc.AddStock(r.Context(), id, in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, updated)
}

// Delete answers DELETE /api/ingredients/{id} → 204.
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
