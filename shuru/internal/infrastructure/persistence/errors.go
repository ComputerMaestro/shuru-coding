package persistence

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"shuru/internal/domain"
)

// Postgres error codes and constraint names this package translates.
const (
	pgUniqueViolation     = "23505"
	pgCheckViolation      = "23514"
	pgForeignKeyViolation = "23503"
	pgSerializationFail   = "40001"
	pgDeadlockDetected    = "40P01"
	pgLockNotAvailable    = "55P03"
	pgConnectionClass     = "08"

	constraintWalletUser       = "wallets_user_id_key"
	constraintIdempotencyKey   = "transactions_idempotency_key_key"
	constraintBalanceNonNeg    = "wallets_balance_non_negative"
	constraintWalletUserFK     = "wallets_user_id_fkey"
	constraintTxnCreatedByFK   = "transactions_created_by_fkey"
	constraintTxnFromWalletFK  = "transactions_from_wallet_id_fkey"
	constraintTxnToWalletFK    = "transactions_to_wallet_id_fkey"
	constraintLedgerWalletFK   = "ledger_entries_wallet_id_fkey"
	internalDatabaseErrMessage = "database error"
)

// mapError translates database errors into domain errors, keeping the
// original error as the cause. Domain errors pass through unchanged.
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := domain.AsAppError(err); ok {
		return err
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if sentinel := sentinelFor(pgErr); sentinel != nil {
			return fmt.Errorf("%w: %w", sentinel, err)
		}
	}
	if errors.Is(err, driver.ErrBadConn) || pgconn.SafeToRetry(err) {
		return fmt.Errorf("%w: %w", domain.ErrTransient, err)
	}
	return domain.WrapError(domain.KindInternal, internalDatabaseErrMessage, err)
}

func sentinelFor(pgErr *pgconn.PgError) error {
	switch pgErr.Code {
	case pgUniqueViolation:
		switch pgErr.ConstraintName {
		case constraintWalletUser:
			return domain.ErrWalletAlreadyExists
		case constraintIdempotencyKey:
			return domain.ErrDuplicateIdempotencyKey
		}
	case pgCheckViolation:
		if pgErr.ConstraintName == constraintBalanceNonNeg {
			return domain.ErrInsufficientBalance
		}
	case pgForeignKeyViolation:
		switch pgErr.ConstraintName {
		case constraintWalletUserFK, constraintTxnCreatedByFK:
			return domain.ErrUserNotFound
		case constraintTxnFromWalletFK, constraintTxnToWalletFK, constraintLedgerWalletFK:
			return domain.ErrWalletNotFound
		}
	case pgSerializationFail, pgDeadlockDetected, pgLockNotAvailable:
		return domain.ErrTransient
	}
	if strings.HasPrefix(pgErr.Code, pgConnectionClass) {
		return domain.ErrTransient
	}
	return nil
}
