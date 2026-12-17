package application

import (
	"context"

	"shuru/internal/domain"
	"shuru/internal/repository"
)

// HealthService exposes liveness and readiness checks.
type HealthService interface {
	Liveness(ctx context.Context) domain.HealthStatus
	Readiness(ctx context.Context) (domain.HealthStatus, error)
}

type healthService struct {
	repo repository.HealthRepository
}

// NewHealthService builds a HealthService backed by the given repository.
func NewHealthService(repo repository.HealthRepository) HealthService {
	return &healthService{repo: repo}
}

func (s *healthService) Liveness(_ context.Context) domain.HealthStatus {
	return domain.HealthStatus{Status: domain.StatusOK}
}

func (s *healthService) Readiness(ctx context.Context) (domain.HealthStatus, error) {
	if err := s.repo.Ping(ctx); err != nil {
		return domain.HealthStatus{}, domain.WrapError(domain.KindUnavailable, "database is unavailable", err).
			WithDetails(map[string]string{"database": domain.StatusDown})
	}
	return domain.HealthStatus{
		Status:     domain.StatusOK,
		Components: map[string]string{"database": domain.StatusUp},
	}, nil
}
