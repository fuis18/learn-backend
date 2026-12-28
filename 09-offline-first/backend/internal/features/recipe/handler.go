package recipe

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"offline-first/internal/platform/apperr"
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

// Create answers POST /api/recipes. A body with a top-level "values" field
// is a batch import (200 with the counts); any other body is one recipe
// (201 with the persisted row and a Location header).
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

// hasValues reports whether the JSON object carries a top-level "values"
// field, which marks POST /api/recipes as a batch import.
func hasValues(body []byte) bool {
	var probe map[string]json.RawMessage
	if json.Unmarshal(body, &probe) != nil {
		return false
	}
	_, ok := probe["values"]
	return ok
}

// Import answers the import body of POST /api/recipes with the counts of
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
