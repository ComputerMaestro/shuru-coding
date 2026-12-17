package domain

// Component health states.
const (
	StatusOK   = "ok"
	StatusUp   = "up"
	StatusDown = "down"
)

// HealthStatus describes the health of the service and its dependencies.
type HealthStatus struct {
	Status     string            `json:"status"`
	Components map[string]string `json:"components,omitempty"`
}
