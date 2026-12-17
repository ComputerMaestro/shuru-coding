package domain

// TransactionType is the kind of end-to-end money movement.
type TransactionType string

const (
	TransactionDeposit  TransactionType = "DEPOSIT"
	TransactionWithdraw TransactionType = "WITHDRAW"
	TransactionTransfer TransactionType = "TRANSFER"
)

// TransactionStatus is the lifecycle state of a transaction:
// PENDING -> COMPLETED | FAILED. Both COMPLETED and FAILED are final.
type TransactionStatus string

const (
	TransactionPending   TransactionStatus = "PENDING"
	TransactionCompleted TransactionStatus = "COMPLETED"
	TransactionFailed    TransactionStatus = "FAILED"
)

// Transaction represents one deposit, withdraw or transfer.
// FromWalletID is nil for deposits; ToWalletID is nil for withdrawals.
type Transaction struct {
	ID             int64
	FromWalletID   *int64
	ToWalletID     *int64
	CreatedBy      int64
	Type           TransactionType
	Amount         int64
	IdempotencyKey string
	Status         TransactionStatus
}

// SameRequest reports whether other describes the same money movement as t.
// It is used to reject an idempotency key reused for a different request.
func (t Transaction) SameRequest(other Transaction) bool {
	return t.Type == other.Type &&
		t.Amount == other.Amount &&
		t.CreatedBy == other.CreatedBy &&
		equalID(t.FromWalletID, other.FromWalletID) &&
		equalID(t.ToWalletID, other.ToWalletID)
}

func equalID(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
