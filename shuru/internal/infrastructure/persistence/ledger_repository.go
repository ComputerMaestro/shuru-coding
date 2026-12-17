package persistence

import (
	"context"

	"gorm.io/gorm"

	"shuru/internal/domain"
	"shuru/internal/repository"
)

type ledgerRepository struct {
	db *gorm.DB
}

// NewLedgerRepository returns a GORM-backed repository.LedgerRepository.
func NewLedgerRepository(db *gorm.DB) repository.LedgerRepository {
	return &ledgerRepository{db: db}
}

// ListByWallet uses keyset pagination on the ledger id (newest first).
func (r *ledgerRepository) ListByWallet(ctx context.Context, walletID, beforeID int64, limit int) ([]domain.LedgerEntry, error) {
	q := r.db.WithContext(ctx).Where("wallet_id = ?", walletID)
	if beforeID > 0 {
		q = q.Where("id < ?", beforeID)
	}

	var rows []ledgerEntryModel
	if err := q.Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, mapError(err)
	}

	entries := make([]domain.LedgerEntry, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, row.toDomain())
	}
	return entries, nil
}
