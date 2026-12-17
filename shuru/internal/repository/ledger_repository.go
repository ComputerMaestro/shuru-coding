package repository

//go:generate go tool mockgen -source=ledger_repository.go -destination=mocks/ledger_repository.go -package=mocks

import (
	"context"

	"shuru/internal/domain"
)

// LedgerRepository reads ledger entries. Entries are written only by the
// money movements in TransactionRepository.
type LedgerRepository interface {
	// ListByWallet returns up to limit entries of walletID, newest first.
	// When beforeID > 0, only entries with ID < beforeID are returned.
	ListByWallet(ctx context.Context, walletID, beforeID int64, limit int) ([]domain.LedgerEntry, error)
}
