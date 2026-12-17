package domain

// Wallet domain errors. They are shared sentinels: compare them with
// errors.Is and never call WithDetails on them. To keep a cause, wrap as
// fmt.Errorf("%w: %w", ErrX, cause).
var (
	ErrUserNotFound        = NewError(KindNotFound, "user not found")
	ErrWalletNotFound      = NewError(KindNotFound, "wallet not found")
	ErrTransactionNotFound = NewError(KindNotFound, "transaction not found")

	ErrWalletAlreadyExists = NewError(KindInvalidInput, "wallet already exists for this user")
	ErrInsufficientBalance = NewError(KindInvalidInput, "insufficient balance")
	ErrAmountOutOfRange    = NewError(KindInvalidInput, "amount must be between 1 and 100000")
	ErrSameWallet          = NewError(KindInvalidInput, "cannot transfer to the same wallet")

	ErrDuplicateIdempotencyKey = NewError(KindConflict, "idempotency key already used")
	ErrIdempotencyKeyReused    = NewError(KindConflict, "idempotency key reused with a different request")
	ErrTransactionFailed       = NewError(KindConflict, "transaction with this idempotency key has failed")
	ErrTransactionNotPending   = NewError(KindConflict, "transaction is not pending")

	ErrTransient = NewError(KindUnavailable, "temporary database failure, please retry")
)
