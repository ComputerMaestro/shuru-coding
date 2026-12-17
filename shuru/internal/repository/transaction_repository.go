package repository

//go:generate go tool mockgen -source=transaction_repository.go -destination=mocks/transaction_repository.go -package=mocks

import (
	"context"

	"shuru/internal/domain"
)

// TransactionRepository persists transactions and executes money movements.
//
// Deposit, Withdraw and Transfer each run in their own database transaction:
// they lock the PENDING transaction row and the wallet row(s), update the
// balance(s), write the ledger entries and mark the transaction COMPLETED,
// all-or-nothing. They return domain.ErrTransactionNotPending if the
// transaction is no longer PENDING.
type TransactionRepository interface {
	// Create inserts txn as PENDING and sets its ID.
	// Returns domain.ErrDuplicateIdempotencyKey if the key was already used.
	Create(ctx context.Context, txn *domain.Transaction) error
	// GetByIdempotencyKey returns domain.ErrTransactionNotFound if absent.
	GetByIdempotencyKey(ctx context.Context, key string) (domain.Transaction, error)

	// Deposit credits the transaction's target wallet and returns it.
	Deposit(ctx context.Context, txnID int64) (domain.Wallet, error)
	// Withdraw debits the transaction's source wallet and returns it.
	Withdraw(ctx context.Context, txnID int64) (domain.Wallet, error)
	// Transfer debits the source and credits the target wallet; it returns
	// the source (sender) wallet.
	Transfer(ctx context.Context, txnID int64) (domain.Wallet, error)

	// MarkFailed moves a PENDING transaction to FAILED.
	MarkFailed(ctx context.Context, txnID int64) error
}
