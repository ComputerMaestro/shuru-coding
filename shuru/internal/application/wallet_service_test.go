package application_test

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"shuru/internal/application"
	"shuru/internal/domain"
	"shuru/internal/repository/mocks"
)

const (
	userID     int64 = 1
	otherUser  int64 = 2
	walletID   int64 = 10
	receiverID int64 = 20
	txnID      int64 = 7
	idemKey          = "6f1c1f5e-8d4e-4f0a-9a52-0d2f5f6f9c11"
)

type deps struct {
	wallets *mocks.MockWalletRepository
	txns    *mocks.MockTransactionRepository
	ledger  *mocks.MockLedgerRepository
}

func newService(t *testing.T) (application.WalletService, deps) {
	ctrl := gomock.NewController(t)
	d := deps{
		wallets: mocks.NewMockWalletRepository(ctrl),
		txns:    mocks.NewMockTransactionRepository(ctrl),
		ledger:  mocks.NewMockLedgerRepository(ctrl),
	}
	return application.NewWalletService(d.wallets, d.txns, d.ledger), d
}

func ptr(v int64) *int64 { return &v }

func ownedWallet(balance int64) domain.Wallet {
	return domain.Wallet{ID: walletID, UserID: userID, Balance: balance}
}

// storedTxn is the transaction a deposit/withdraw/transfer of amount 50 by
// userID records, in the given status.
func storedTxn(typ domain.TransactionType, status domain.TransactionStatus) domain.Transaction {
	txn := domain.Transaction{
		ID: txnID, CreatedBy: userID, Type: typ, Amount: 50,
		IdempotencyKey: idemKey, Status: status,
	}
	switch typ {
	case domain.TransactionDeposit:
		txn.ToWalletID = ptr(walletID)
	case domain.TransactionWithdraw:
		txn.FromWalletID = ptr(walletID)
	case domain.TransactionTransfer:
		txn.FromWalletID, txn.ToWalletID = ptr(walletID), ptr(receiverID)
	}
	return txn
}

// expectCreate makes txns.Create succeed and assign txnID.
func expectCreate(d deps, want domain.TransactionType) {
	d.txns.EXPECT().Create(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, txn *domain.Transaction) error {
			if txn.Type != want {
				return errors.New("unexpected transaction type " + string(txn.Type))
			}
			txn.ID = txnID
			txn.Status = domain.TransactionPending
			return nil
		})
}

func expectDuplicate(d deps, existing domain.Transaction) {
	d.txns.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.ErrDuplicateIdempotencyKey)
	d.txns.EXPECT().GetByIdempotencyKey(gomock.Any(), idemKey).Return(existing, nil)
}

func TestWalletService_Deposit(t *testing.T) {
	validInput := application.MovementInput{UserID: userID, WalletID: walletID, Amount: 50, IdempotencyKey: idemKey}

	tests := []struct {
		name        string
		amount      *int64 // overrides the valid amount when set
		setup       func(d deps)
		wantErr     error
		wantBalance int64
	}{
		{
			name:    "amount below minimum",
			amount:  ptr(0),
			wantErr: domain.ErrAmountOutOfRange,
		},
		{
			name:    "amount above maximum",
			amount:  ptr(domain.MaxAmount + 1),
			wantErr: domain.ErrAmountOutOfRange,
		},
		{
			name: "wallet not found",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(domain.Wallet{}, domain.ErrWalletNotFound)
			},
			wantErr: domain.ErrWalletNotFound,
		},
		{
			name: "wallet owned by another user is not found",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).
					Return(domain.Wallet{ID: walletID, UserID: otherUser}, nil)
			},
			wantErr: domain.ErrWalletNotFound,
		},
		{
			name: "success",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				expectCreate(d, domain.TransactionDeposit)
				d.txns.EXPECT().Deposit(gomock.Any(), txnID).Return(ownedWallet(150), nil)
			},
			wantBalance: 150,
		},
		{
			name: "replay of completed transaction does not move money again",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(150), nil).Times(2)
				expectDuplicate(d, storedTxn(domain.TransactionDeposit, domain.TransactionCompleted))
			},
			wantBalance: 150,
		},
		{
			name: "replay of failed transaction",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				expectDuplicate(d, storedTxn(domain.TransactionDeposit, domain.TransactionFailed))
			},
			wantErr: domain.ErrTransactionFailed,
		},
		{
			name: "idempotency key reused with a different request",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				other := storedTxn(domain.TransactionDeposit, domain.TransactionCompleted)
				other.Amount = 999
				expectDuplicate(d, other)
			},
			wantErr: domain.ErrIdempotencyKeyReused,
		},
		{
			name: "pending transaction with same key is resumed",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				expectDuplicate(d, storedTxn(domain.TransactionDeposit, domain.TransactionPending))
				d.txns.EXPECT().Deposit(gomock.Any(), txnID).Return(ownedWallet(150), nil)
			},
			wantBalance: 150,
		},
		{
			name: "transient error is retried",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				expectCreate(d, domain.TransactionDeposit)
				gomock.InOrder(
					d.txns.EXPECT().Deposit(gomock.Any(), txnID).Return(domain.Wallet{}, domain.ErrTransient),
					d.txns.EXPECT().Deposit(gomock.Any(), txnID).Return(ownedWallet(150), nil),
				)
			},
			wantBalance: 150,
		},
		{
			name: "transient errors exhaust retries and mark failed",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				expectCreate(d, domain.TransactionDeposit)
				d.txns.EXPECT().Deposit(gomock.Any(), txnID).Return(domain.Wallet{}, domain.ErrTransient).Times(4)
				d.txns.EXPECT().MarkFailed(gomock.Any(), txnID).Return(nil)
			},
			wantErr: domain.ErrTransient,
		},
		{
			name: "concurrent request completed it first",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(150), nil).Times(2)
				expectCreate(d, domain.TransactionDeposit)
				d.txns.EXPECT().Deposit(gomock.Any(), txnID).Return(domain.Wallet{}, domain.ErrTransactionNotPending)
				d.txns.EXPECT().GetByIdempotencyKey(gomock.Any(), idemKey).
					Return(storedTxn(domain.TransactionDeposit, domain.TransactionCompleted), nil)
			},
			wantBalance: 150,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, d := newService(t)
			if tt.setup != nil {
				tt.setup(d)
			}
			in := validInput
			if tt.amount != nil {
				in.Amount = *tt.amount
			}

			res, err := svc.Deposit(context.Background(), in)
			assertResult(t, res, err, tt.wantErr, tt.wantBalance)
		})
	}
}

func TestWalletService_Withdraw(t *testing.T) {
	in := application.MovementInput{UserID: userID, WalletID: walletID, Amount: 50, IdempotencyKey: idemKey}

	tests := []struct {
		name        string
		setup       func(d deps)
		wantErr     error
		wantBalance int64
	}{
		{
			name: "success",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				expectCreate(d, domain.TransactionWithdraw)
				d.txns.EXPECT().Withdraw(gomock.Any(), txnID).Return(ownedWallet(50), nil)
			},
			wantBalance: 50,
		},
		{
			name: "insufficient balance marks failed without retry",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(10), nil)
				expectCreate(d, domain.TransactionWithdraw)
				d.txns.EXPECT().Withdraw(gomock.Any(), txnID).Return(domain.Wallet{}, domain.ErrInsufficientBalance).Times(1)
				d.txns.EXPECT().MarkFailed(gomock.Any(), txnID).Return(nil)
			},
			wantErr: domain.ErrInsufficientBalance,
		},
		{
			name: "mark failed error is joined with the cause",
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(10), nil)
				expectCreate(d, domain.TransactionWithdraw)
				d.txns.EXPECT().Withdraw(gomock.Any(), txnID).Return(domain.Wallet{}, domain.ErrInsufficientBalance)
				d.txns.EXPECT().MarkFailed(gomock.Any(), txnID).Return(errors.New("db down"))
			},
			wantErr: domain.ErrInsufficientBalance,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, d := newService(t)
			tt.setup(d)
			res, err := svc.Withdraw(context.Background(), in)
			assertResult(t, res, err, tt.wantErr, tt.wantBalance)
		})
	}
}

func TestWalletService_Transfer(t *testing.T) {
	validInput := application.TransferInput{
		MovementInput:    application.MovementInput{UserID: userID, WalletID: walletID, Amount: 50, IdempotencyKey: idemKey},
		ReceiverWalletID: receiverID,
	}

	tests := []struct {
		name        string
		receiver    int64
		setup       func(d deps)
		wantErr     error
		wantBalance int64
	}{
		{
			name:     "same wallet",
			receiver: walletID,
			wantErr:  domain.ErrSameWallet,
		},
		{
			name:     "receiver not found",
			receiver: receiverID,
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				d.wallets.EXPECT().GetByID(gomock.Any(), receiverID).Return(domain.Wallet{}, domain.ErrWalletNotFound)
			},
			wantErr: domain.ErrWalletNotFound,
		},
		{
			name:     "sender owned by another user",
			receiver: receiverID,
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).
					Return(domain.Wallet{ID: walletID, UserID: otherUser}, nil)
			},
			wantErr: domain.ErrWalletNotFound,
		},
		{
			name:     "success",
			receiver: receiverID,
			setup: func(d deps) {
				d.wallets.EXPECT().GetByID(gomock.Any(), walletID).Return(ownedWallet(100), nil)
				d.wallets.EXPECT().GetByID(gomock.Any(), receiverID).
					Return(domain.Wallet{ID: receiverID, UserID: otherUser}, nil)
				expectCreate(d, domain.TransactionTransfer)
				d.txns.EXPECT().Transfer(gomock.Any(), txnID).Return(ownedWallet(50), nil)
			},
			wantBalance: 50,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, d := newService(t)
			if tt.setup != nil {
				tt.setup(d)
			}
			in := validInput
			in.ReceiverWalletID = tt.receiver
			res, err := svc.Transfer(context.Background(), in)
			assertResult(t, res, err, tt.wantErr, tt.wantBalance)
		})
	}
}

func TestWalletService_History(t *testing.T) {
	entries := func(n int) []domain.LedgerEntry {
		out := make([]domain.LedgerEntry, n)
		for i := range out {
			out[i] = domain.LedgerEntry{ID: int64(100 - i), WalletID: walletID}
		}
		return out
	}

	tests := []struct {
		name           string
		repoEntries    []domain.LedgerEntry
		walletOwner    int64
		wantErr        error
		wantLen        int
		wantNextCursor int64
	}{
		{name: "partial page has no next cursor", repoEntries: entries(3), walletOwner: userID, wantLen: 3},
		{name: "exactly one page", repoEntries: entries(10), walletOwner: userID, wantLen: 10},
		{name: "more pages", repoEntries: entries(11), walletOwner: userID, wantLen: 10, wantNextCursor: 91},
		{name: "not owner", walletOwner: otherUser, wantErr: domain.ErrWalletNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, d := newService(t)
			d.wallets.EXPECT().GetByID(gomock.Any(), walletID).
				Return(domain.Wallet{ID: walletID, UserID: tt.walletOwner}, nil)
			if tt.wantErr == nil {
				d.ledger.EXPECT().ListByWallet(gomock.Any(), walletID, int64(0), application.HistoryPageSize+1).
					Return(tt.repoEntries, nil)
			}

			page, err := svc.History(context.Background(), userID, walletID, 0)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(page.Entries) != tt.wantLen || page.NextCursor != tt.wantNextCursor {
				t.Fatalf("got %d entries, cursor %d; want %d, %d",
					len(page.Entries), page.NextCursor, tt.wantLen, tt.wantNextCursor)
			}
		})
	}
}

func assertResult(t *testing.T, res application.MovementResult, err, wantErr error, wantBalance int64) {
	t.Helper()
	if wantErr != nil {
		if !errors.Is(err, wantErr) {
			t.Fatalf("err = %v, want %v", err, wantErr)
		}
		return
	}
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Transaction.Status != domain.TransactionCompleted {
		t.Errorf("status = %s, want COMPLETED", res.Transaction.Status)
	}
	if res.Balance != wantBalance {
		t.Errorf("balance = %d, want %d", res.Balance, wantBalance)
	}
}
