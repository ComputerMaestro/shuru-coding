package handlers

import (
	"net/http"

	"shuru/internal/application"
	"shuru/pkg/response"
)

// HealthHandler serves liveness and readiness probes.
type HealthHandler struct {
	svc application.HealthService
}

func NewHealthHandler(svc application.HealthService) *HealthHandler {
	return &HealthHandler{svc: svc}
}

// Health is the liveness probe: the process is up and serving.
func (h *HealthHandler) Health(w http.ResponseWriter, r *http.Request) error {
	response.Success(w, http.StatusOK, h.svc.Liveness(r.Context()))
	return nil
}

// Ready is the readiness probe: dependencies (database) are reachable.
func (h *HealthHandler) Ready(w http.ResponseWriter, r *http.Request) error {
	status, err := h.svc.Readiness(r.Context())
	if err != nil {
		return err
	}
	response.Success(w, http.StatusOK, status)
	return nil
}
