package unit

import (
	"net/http"
	"strconv"

	"offline-first/internal/platform/httpx"
)

// Handler exposes the unit endpoints. It is the only file of the slice that
// imports net/http.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// List answers GET /api/units.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	units, err := h.svc.List(r.Context())
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, units)
}

// Get answers GET /api/units/{id}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	u, err := h.svc.Get(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, u)
}

// Create answers POST /api/units → 201 with the persisted row.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var in Unit
	if err := httpx.ReadJSON(r, &in); err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	created, err := h.svc.Create(r.Context(), in)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	w.Header().Set("Location", "/api/units/"+strconv.Itoa(created.ID))
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// Update answers PATCH /api/units/{id} with the row after the patch.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := httpx.PathID(r)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}

	var patch UnitPatch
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

// Delete answers DELETE /api/units/{id} → 204.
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
