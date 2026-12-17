package persistence

import (
	"context"
	"errors"
	"sync"
	"testing"

	"shuru/internal/domain"
)

func TestWalletRepository(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	w, err := f.wallets.Create(ctx, 1)
	if err != nil || w.ID == 0 || w.Balance != 0 {
		t.Fatalf("create = %+v, %v", w, err)
	}

	tests := []struct {
		name    string
		run     func() error
		wantErr error
	}{
		{"duplicate wallet for user", func() error { _, err := f.wallets.Create(ctx, 1); return err }, domain.ErrWalletAlreadyExists},
		{"unknown user", func() error { _, err := f.wallets.Create(ctx, 999); return err }, domain.ErrUserNotFound},
		{"missing wallet", func() error { _, err := f.wallets.GetByID(ctx, 999); return err }, domain.ErrWalletNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestTransactionRepository_Movements(t *testing.T) {
	tests := []struct {
		name         string
		typ          domain.TransactionType
		amount       int64
		wantErr      error
		wantFrom     int64 // expected balance of wallet A (starts at 100)
		wantTo       int64 // expected balance of wallet B (starts at 0)
		wantLedger   int64
		wantStatus   domain.TransactionStatus
		wantReturned int64 // balance of the returned wallet
	}{
		{name: "deposit", typ: domain.TransactionDeposit, amount: 40,
			wantFrom: 100, wantTo: 40, wantLedger: 1, wantStatus: domain.TransactionCompleted, wantReturned: 40},
		{name: "withdraw", typ: domain.TransactionWithdraw, amount: 40,
			wantFrom: 60, wantTo: 0, wantLedger: 1, wantStatus: domain.TransactionCompleted, wantReturned: 60},
		{name: "transfer", typ: domain.TransactionTransfer, amount: 40,
			wantFrom: 60, wantTo: 40, wantLedger: 2, wantStatus: domain.TransactionCompleted, wantReturned: 60},
		{name: "withdraw insufficient rolls back", typ: domain.TransactionWithdraw, amount: 101, wantErr: domain.ErrInsufficientBalance,
			wantFrom: 100, wantTo: 0, wantLedger: 0, wantStatus: domain.TransactionPending},
		{name: "transfer insufficient rolls back", typ: domain.TransactionTransfer, amount: 101, wantErr: domain.ErrInsufficientBalance,
			wantFrom: 100, wantTo: 0, wantLedger: 0, wantStatus: domain.TransactionPending},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := context.Background()
			a := f.wallet(t, 1, 100)
			b := f.wallet(t, 2, 0)

			var (
				txn domain.Transaction
				got domain.Wallet
				err error
			)
			switch tt.typ {
			case domain.TransactionDeposit:
				txn = f.pending(t, tt.typ, 0, b.ID, tt.amount)
				got, err = f.txns.Deposit(ctx, txn.ID)
			case domain.TransactionWithdraw:
				txn = f.pending(t, tt.typ, a.ID, 0, tt.amount)
				got, err = f.txns.Withdraw(ctx, txn.ID)
			case domain.TransactionTransfer:
				txn = f.pending(t, tt.typ, a.ID, b.ID, tt.amount)
				got, err = f.txns.Transfer(ctx, txn.ID)
			}

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && got.Balance != tt.wantReturned {
				t.Errorf("returned balance = %d, want %d", got.Balance, tt.wantReturned)
			}
			if bal := f.balance(t, a.ID); bal != tt.wantFrom {
				t.Errorf("wallet A balance = %d, want %d", bal, tt.wantFrom)
			}
			if bal := f.balance(t, b.ID); bal != tt.wantTo {
				t.Errorf("wallet B balance = %d, want %d", bal, tt.wantTo)
			}
			if n := f.ledgerCount(t, txn.ID); n != tt.wantLedger {
				t.Errorf("ledger entries = %d, want %d", n, tt.wantLedger)
			}
			if st := f.status(t, txn.IdempotencyKey); st != tt.wantStatus {
				t.Errorf("status = %s, want %s", st, tt.wantStatus)
			}
		})
	}
}

func TestTransactionRepository_StateGuards(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := f.wallet(t, 1, 0)

	done := f.pending(t, domain.TransactionDeposit, 0, w.ID, 10)
	if _, err := f.txns.Deposit(ctx, done.ID); err != nil {
		t.Fatalf("deposit: %v", err)
	}

	t.Run("completed transaction is not applied twice", func(t *testing.T) {
		if _, err := f.txns.Deposit(ctx, done.ID); !errors.Is(err, domain.ErrTransactionNotPending) {
			t.Fatalf("err = %v, want ErrTransactionNotPending", err)
		}
		if bal := f.balance(t, w.ID); bal != 10 {
			t.Fatalf("balance = %d, want 10", bal)
		}
	})

	t.Run("duplicate idempotency key", func(t *testing.T) {
		dup := domain.Transaction{CreatedBy: 1, Type: domain.TransactionDeposit, Amount: 10,
			ToWalletID: &w.ID, IdempotencyKey: done.IdempotencyKey}
		if err := f.txns.Create(ctx, &dup); !errors.Is(err, domain.ErrDuplicateIdempotencyKey) {
			t.Fatalf("err = %v, want ErrDuplicateIdempotencyKey", err)
		}
	})

	t.Run("mark failed only from pending", func(t *testing.T) {
		p := f.pending(t, domain.TransactionDeposit, 0, w.ID, 10)
		if err := f.txns.MarkFailed(ctx, p.ID); err != nil {
			t.Fatalf("mark failed: %v", err)
		}
		if st := f.status(t, p.IdempotencyKey); st != domain.TransactionFailed {
			t.Fatalf("status = %s, want FAILED", st)
		}
		if err := f.txns.MarkFailed(ctx, p.ID); !errors.Is(err, domain.ErrTransactionNotPending) {
			t.Fatalf("err = %v, want ErrTransactionNotPending", err)
		}
		if err := f.txns.MarkFailed(ctx, done.ID); !errors.Is(err, domain.ErrTransactionNotPending) {
			t.Fatalf("completed: err = %v, want ErrTransactionNotPending", err)
		}
	})
}

// Opposite transfers between the same two wallets run concurrently: wallet
// rows are locked in id order, so there must be no deadlock, no lost update
// and the total balance must be conserved.
func TestTransactionRepository_ConcurrentTransfers(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.wallet(t, 1, 1000)
	b := f.wallet(t, 2, 1000)

	const perDirection = 20
	type job struct{ from, to int64 }
	jobs := make([]domain.Transaction, 0, 2*perDirection)
	for i := 0; i < perDirection; i++ {
		for _, j := range []job{{a.ID, b.ID}, {b.ID, a.ID}} {
			jobs = append(jobs, f.pending(t, domain.TransactionTransfer, j.from, j.to, 10))
		}
	}

	var wg sync.WaitGroup
	errs := make(chan error, len(jobs))
	for _, txn := range jobs {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			if _, err := f.txns.Transfer(ctx, id); err != nil {
				errs <- err
			}
		}(txn.ID)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("transfer failed: %v", err)
	}

	balA, balB := f.balance(t, a.ID), f.balance(t, b.ID)
	if balA != 1000 || balB != 1000 {
		t.Fatalf("balances = %d, %d; want 1000, 1000", balA, balB)
	}
}

func TestLedgerRepository_ListByWallet(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	w := f.wallet(t, 1, 0)
	for i := 0; i < 25; i++ {
		txn := f.pending(t, domain.TransactionDeposit, 0, w.ID, 1)
		if _, err := f.txns.Deposit(ctx, txn.ID); err != nil {
			t.Fatalf("deposit: %v", err)
		}
	}

	var (
		cursor int64
		seen   []int64
	)
	for pages := 0; pages < 10; pages++ {
		entries, err := f.ledger.ListByWallet(ctx, w.ID, cursor, 10)
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, e := range entries {
			seen = append(seen, e.ID)
		}
		if len(entries) < 10 {
			break
		}
		cursor = entries[len(entries)-1].ID
	}

	if len(seen) != 25 {
		t.Fatalf("saw %d entries, want 25", len(seen))
	}
	for i := 1; i < len(seen); i++ {
		if seen[i] >= seen[i-1] {
			t.Fatalf("entries not strictly newest-first: %v", seen)
		}
	}
}
