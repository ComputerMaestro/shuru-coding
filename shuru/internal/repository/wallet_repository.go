package repository

//go:generate go tool mockgen -source=wallet_repository.go -destination=mocks/wallet_repository.go -package=mocks

import (
	"context"

	"shuru/internal/domain"
)

// WalletRepository persists wallets.
type WalletRepository interface {
	// Create stores a zero-balance wallet for userID.
	// Returns domain.ErrWalletAlreadyExists if the user already has one.
	Create(ctx context.Context, userID int64) (domain.Wallet, error)
	// GetByID returns domain.ErrWalletNotFound if the wallet does not exist.
	GetByID(ctx context.Context, id int64) (domain.Wallet, error)
}
