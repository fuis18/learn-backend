package presentation

import (
	"net/http"
	"strconv"

	"offline-first/internal/platform/httpx"
)

// Handler exposes the presentation endpoints (mounted under
// /api/admin/presentations). It is a thin wiring layer on top of the
// service; every rule lives in the service.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List answers GET /api/admin/presentations. With no query it returns the
// whole catalog; with ?ingredientId= only that ingredient's presentations;
// with ?like= the ones whose ingredient or supplier name contains it
// (capped at 20).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	ingredientID, _ := strconv.Atoi(r.URL.Query().Get("ingredientId"))
	f := ListFilter{
		IngredientID: ingredientID,
		Like:         r.URL.Query().Get("like"),
	}

	items, err := h.svc.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, items)
}

// Get answers GET /api/admin/presentations/{id}.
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

// Create answers POST /api/admin/presentations → 201 with the persisted row
// and a Location header.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var in PresentationInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	created, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/admin/presentations/"+strconv.Itoa(created.ID))
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// Update answers PATCH /api/admin/presentations/{id} with the row after the
// patch.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var patch PresentationPatch
	if err := httpx.ReadJSON(r, &patch); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	item, err := h.svc.Update(r.Context(), id, patch)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

// Delete answers DELETE /api/admin/presentations/{id} → 204.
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
