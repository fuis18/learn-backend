package inventory

import (
        "net/http"
        "strconv"

        "offline-first/internal/platform/apperr"
        "offline-first/internal/platform/httpx"
)

// Handler exposes the inventory endpoints. It is the only file of the slice
// that imports net/http: it reads the request (path parameter, query
// string, JSON body), delegates to the service with a context and writes
// the answer through httpx. No SQL, no pgconn, no business rule lives here.
type Handler struct {
        svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
        return &Handler{svc: svc}
}

// List answers GET /api/inventory. With no query it returns the whole
// catalog; with ?like= it returns the stock rows whose name contains it
// (capped at 20).
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
        f := ListFilter{
                Like: r.URL.Query().Get("like"),
        }

        items, err := h.svc.List(r.Context(), f)
        if err != nil {
                httpx.WriteError(w, r, err)
                return
        }
        httpx.WriteJSON(w, http.StatusOK, items)
}

// Get answers GET /api/inventory/{id}.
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

// Create answers POST /api/inventory → 201 with the persisted row and a
// Location header.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
        var in InventoryInput
        if err := httpx.ReadJSON(r, &in); err != nil {
                httpx.WriteError(w, r, err)
                return
        }

        created, err := h.svc.Create(r.Context(), in)
        if err != nil {
                httpx.WriteError(w, r, err)
                return
        }

        w.Header().Set("Location", "/api/inventory/"+strconv.Itoa(created.ID))
        httpx.WriteJSON(w, http.StatusCreated, created)
}

// Update answers PATCH /api/inventory/{id} with the row after the patch.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
        id, err := httpx.PathID(r)
        if err != nil {
                httpx.WriteError(w, r, err)
                return
        }

        var patch InventoryPatch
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

// AddStock answers POST /api/inventory/{id}/stock → 200 with the row after
// the addition. The body carries the quantity and the optional unit it is
// measured in (the ingredient's own unit when absent); the service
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

        item, err := h.svc.AddStock(r.Context(), id, in)
        if err != nil {
                httpx.WriteError(w, r, err)
                return
        }
        httpx.WriteJSON(w, http.StatusOK, item)
}

// Quote answers GET /api/inventory/quote?ingredientId=&quantity=&unitId=
// with the supplier comparison for buying that much of that ingredient:
// every presentation (packages it would take, what it costs, what arrives,
// what is left over, the score) ordered by score, the winner flagged.
// unitId is optional — the quantity is read in the ingredient's own unit
// when absent.
func (h *Handler) Quote(w http.ResponseWriter, r *http.Request) {
        ingredientID, err := strconv.Atoi(r.URL.Query().Get("ingredientId"))
        if err != nil || ingredientID <= 0 {
                httpx.WriteError(w, r, apperr.Invalid("ingredientId must be a positive integer"))
                return
        }

        quantity, err := strconv.ParseFloat(r.URL.Query().Get("quantity"), 64)
        if err != nil || quantity <= 0 {
                httpx.WriteError(w, r, apperr.Invalid("quantity must be > 0"))
                return
        }

        unitID, _ := strconv.Atoi(r.URL.Query().Get("unitId"))

        quote, err := h.svc.Quote(r.Context(), ingredientID, quantity, unitID)
        if err != nil {
                httpx.WriteError(w, r, err)
                return
        }
        httpx.WriteJSON(w, http.StatusOK, quote)
}

// Delete answers DELETE /api/inventory/{id} → 204.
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
