package domain

// Limits for a single money movement (deposit, withdraw or transfer).
const (
	MinAmount int64 = 1
	MaxAmount int64 = 100000
)

// Wallet holds a user's balance. The balance can never go below zero.
type Wallet struct {
	ID      int64
	UserID  int64
	Balance int64
}

// ValidateAmount checks that amount is within [MinAmount, MaxAmount].
func ValidateAmount(amount int64) error {
	if amount < MinAmount || amount > MaxAmount {
		return ErrAmountOutOfRange
	}
	return nil
}

// Credit adds amount to the balance.
func (w *Wallet) Credit(amount int64) {
	w.Balance += amount
}

// Debit subtracts amount from the balance, refusing to go below zero.
func (w *Wallet) Debit(amount int64) error {
	if w.Balance < amount {
		return ErrInsufficientBalance
	}
	w.Balance -= amount
	return nil
}
