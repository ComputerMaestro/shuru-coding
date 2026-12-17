package persistence

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"shuru/internal/domain"
)

func TestMapError(t *testing.T) {
	pg := func(code, constraint string) error {
		return fmt.Errorf("query: %w", &pgconn.PgError{Code: code, ConstraintName: constraint})
	}

	tests := []struct {
		name     string
		err      error
		want     error
		wantKind domain.ErrorKind
	}{
		{"nil", nil, nil, ""},
		{"wallet per user", pg(pgUniqueViolation, constraintWalletUser), domain.ErrWalletAlreadyExists, domain.KindInvalidInput},
		{"idempotency key", pg(pgUniqueViolation, constraintIdempotencyKey), domain.ErrDuplicateIdempotencyKey, domain.KindConflict},
		{"negative balance", pg(pgCheckViolation, constraintBalanceNonNeg), domain.ErrInsufficientBalance, domain.KindInvalidInput},
		{"unknown user", pg(pgForeignKeyViolation, constraintWalletUserFK), domain.ErrUserNotFound, domain.KindNotFound},
		{"unknown wallet", pg(pgForeignKeyViolation, constraintTxnToWalletFK), domain.ErrWalletNotFound, domain.KindNotFound},
		{"deadlock", pg(pgDeadlockDetected, ""), domain.ErrTransient, domain.KindUnavailable},
		{"serialization", pg(pgSerializationFail, ""), domain.ErrTransient, domain.KindUnavailable},
		{"connection failure", pg("08006", ""), domain.ErrTransient, domain.KindUnavailable},
		{"domain error passes through", domain.ErrInsufficientBalance, domain.ErrInsufficientBalance, domain.KindInvalidInput},
		{"other unique violation", pg(pgUniqueViolation, "something_else"), nil, domain.KindInternal},
		{"unknown error", errors.New("boom"), nil, domain.KindInternal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapError(tt.err)
			if tt.err == nil {
				if got != nil {
					t.Fatalf("got %v, want nil", got)
				}
				return
			}
			if tt.want != nil && !errors.Is(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			appErr, ok := domain.AsAppError(got)
			if !ok || appErr.Kind != tt.wantKind {
				t.Fatalf("kind = %v, want %s", appErr, tt.wantKind)
			}
			if !errors.Is(got, tt.err) {
				t.Fatalf("cause %v not preserved in %v", tt.err, got)
			}
		})
	}
}
