package recipe

import (
	"net/http"
	"strconv"

	"offline-first/internal/platform/httpx"
)

// Handler exposes the recipe endpoints. It is the only file of the slice
// that imports net/http.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List answers GET /api/recipes. With no query it returns the whole catalog;
// with ?like= it returns the recipes whose name contains it (capped at 20).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	f := ListFilter{
		Like: r.URL.Query().Get("like"),
	}

	recipes, err := h.svc.List(r.Context(), f)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, recipes)
}

// Get answers GET /api/recipes/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	recipe, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, recipe)
}

// Create answers POST /api/recipes → 201 with the persisted row.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var in RecipeInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	recipe, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/recipes/"+strconv.Itoa(recipe.ID))
	httpx.WriteJSON(w, http.StatusCreated, recipe)
}

// Update answers PUT /api/recipes/{id} with the replaced row.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var in RecipeInput
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	recipe, err := h.svc.Update(r.Context(), id, in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, recipe)
}

// Delete answers DELETE /api/recipes/{id} → 204.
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
