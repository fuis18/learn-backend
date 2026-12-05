package health

import (
	"net/http"

	"offline-first/internal/platform/httpx"
)

type checkResult struct {
	Status    string `json:"status"`
	LatencyMs int64  `json:"latency_ms"`
}

type healthResponse struct {
	Status string                 `json:"status"`
	Checks map[string]checkResult `json:"checks,omitempty"`
}

// Handler answers GET /health and GET /api/health: 200 when PostgreSQL
// answers the ping, 503 with the same body when it does not.
type Handler struct {
	svc *Service
}

// NewHandler wires the handler to its service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Check verifies that the server and PostgreSQL are reachable.
func (h *Handler) Check(w http.ResponseWriter, r *http.Request) {
	latency, err := h.svc.Check(r.Context())
	if err != nil {
		httpx.WriteJSON(w, http.StatusServiceUnavailable, healthResponse{
			Status: "down",
			Checks: map[string]checkResult{
				"postgres": {Status: "down", LatencyMs: latency.Milliseconds()},
			},
		})
		return
	}

	httpx.WriteJSON(w, http.StatusOK, healthResponse{
		Status: "ok",
		Checks: map[string]checkResult{
			"postgres": {Status: "up", LatencyMs: latency.Milliseconds()},
		},
	})
}
