// Package persistence contains GORM implementations of the repository ports.
package persistence

import (
	"context"

	"gorm.io/gorm"

	"shuru/internal/domain"
	"shuru/internal/repository"
)

type healthRepository struct {
	db *gorm.DB
}

// NewHealthRepository returns a GORM-backed repository.HealthRepository.
func NewHealthRepository(db *gorm.DB) repository.HealthRepository {
	return &healthRepository{db: db}
}

func (r *healthRepository) Ping(ctx context.Context) error {
	sqlDB, err := r.db.DB()
	if err != nil {
		return domain.WrapError(domain.KindInternal, "database handle unavailable", err)
	}
	if err := sqlDB.PingContext(ctx); err != nil {
		return domain.WrapError(domain.KindUnavailable, "database ping failed", err)
	}
	return nil
}
