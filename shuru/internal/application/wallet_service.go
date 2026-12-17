package application

//go:generate go tool mockgen -source=wallet_service.go -destination=mocks/wallet_service.go -package=mocks

import (
	"context"
	"errors"
	"time"

	"shuru/internal/domain"
	"shuru/internal/repository"
)

const (
	// HistoryPageSize is the number of ledger entries returned per page.
	HistoryPageSize = 10
	// maxRetries is how many times a money movement is retried after a
	// transient database error before the transaction is marked FAILED.
	maxRetries   = 3
	retryBackoff = 50 * time.Millisecond
)

// MovementInput describes a deposit or withdraw requested by UserID on WalletID.
type MovementInput struct {
	UserID         int64
	WalletID       int64
	Amount         int64
	IdempotencyKey string
}

// TransferInput describes a transfer from WalletID to ReceiverWalletID.
type TransferInput struct {
	MovementInput
	ReceiverWalletID int64
}

// MovementResult is the outcome of a money movement. Balance is the balance
// of the caller's wallet.
type MovementResult struct {
	Transaction domain.Transaction
	Balance     int64
}

// HistoryPage is one page of a wallet's ledger, newest first. NextCursor is
// 0 when there are no more entries.
type HistoryPage struct {
	Entries    []domain.LedgerEntry
	NextCursor int64
}

// WalletService implements the wallet use cases.
type WalletService interface {
	CreateWallet(ctx context.Context, userID int64) (domain.Wallet, error)
	Deposit(ctx context.Context, in MovementInput) (MovementResult, error)
	Withdraw(ctx context.Context, in MovementInput) (MovementResult, error)
	Transfer(ctx context.Context, in TransferInput) (MovementResult, error)
	GetBalance(ctx context.Context, userID, walletID int64) (domain.Wallet, error)
	History(ctx context.Context, userID, walletID, cursor int64) (HistoryPage, error)
}

type walletService struct {
	wallets repository.WalletRepository
	txns    repository.TransactionRepository
	ledger  repository.LedgerRepository
}

// NewWalletService builds a WalletService on top of the repository ports.
func NewWalletService(
	wallets repository.WalletRepository,
	txns repository.TransactionRepository,
	ledger repository.LedgerRepository,
) WalletService {
	return &walletService{wallets: wallets, txns: txns, ledger: ledger}
}

func (s *walletService) CreateWallet(ctx context.Context, userID int64) (domain.Wallet, error) {
	return s.wallets.Create(ctx, userID)
}

func (s *walletService) Deposit(ctx context.Context, in MovementInput) (MovementResult, error) {
	if err := domain.ValidateAmount(in.Amount); err != nil {
		return MovementResult{}, err
	}
	if _, err := s.ownedWallet(ctx, in.UserID, in.WalletID); err != nil {
		return MovementResult{}, err
	}

	txn := domain.Transaction{
		ToWalletID:     &in.WalletID,
		CreatedBy:      in.UserID,
		Type:           domain.TransactionDeposit,
		Amount:         in.Amount,
		IdempotencyKey: in.IdempotencyKey,
	}
	return s.execute(ctx, txn, s.txns.Deposit, in.WalletID)
}

func (s *walletService) Withdraw(ctx context.Context, in MovementInput) (MovementResult, error) {
	if err := domain.ValidateAmount(in.Amount); err != nil {
		return MovementResult{}, err
	}
	if _, err := s.ownedWallet(ctx, in.UserID, in.WalletID); err != nil {
		return MovementResult{}, err
	}

	txn := domain.Transaction{
		FromWalletID:   &in.WalletID,
		CreatedBy:      in.UserID,
		Type:           domain.TransactionWithdraw,
		Amount:         in.Amount,
		IdempotencyKey: in.IdempotencyKey,
	}
	return s.execute(ctx, txn, s.txns.Withdraw, in.WalletID)
}

func (s *walletService) Transfer(ctx context.Context, in TransferInput) (MovementResult, error) {
	if err := domain.ValidateAmount(in.Amount); err != nil {
		return MovementResult{}, err
	}
	if in.ReceiverWalletID == in.WalletID {
		return MovementResult{}, domain.ErrSameWallet
	}
	if _, err := s.ownedWallet(ctx, in.UserID, in.WalletID); err != nil {
		return MovementResult{}, err
	}
	if _, err := s.wallets.GetByID(ctx, in.ReceiverWalletID); err != nil {
		return MovementResult{}, err
	}

	txn := domain.Transaction{
		FromWalletID:   &in.WalletID,
		ToWalletID:     &in.ReceiverWalletID,
		CreatedBy:      in.UserID,
		Type:           domain.TransactionTransfer,
		Amount:         in.Amount,
		IdempotencyKey: in.IdempotencyKey,
	}
	return s.execute(ctx, txn, s.txns.Transfer, in.WalletID)
}

func (s *walletService) GetBalance(ctx context.Context, userID, walletID int64) (domain.Wallet, error) {
	return s.ownedWallet(ctx, userID, walletID)
}

func (s *walletService) History(ctx context.Context, userID, walletID, cursor int64) (HistoryPage, error) {
	if _, err := s.ownedWallet(ctx, userID, walletID); err != nil {
		return HistoryPage{}, err
	}

	// Fetch one extra entry to know whether another page exists.
	entries, err := s.ledger.ListByWallet(ctx, walletID, cursor, HistoryPageSize+1)
	if err != nil {
		return HistoryPage{}, err
	}

	page := HistoryPage{Entries: entries}
	if len(entries) > HistoryPageSize {
		page.Entries = entries[:HistoryPageSize]
		page.NextCursor = page.Entries[HistoryPageSize-1].ID
	}
	return page, nil
}

// ownedWallet returns the wallet if it belongs to userID. A wallet owned by
// someone else is reported as not found so wallet ids are not leaked.
func (s *walletService) ownedWallet(ctx context.Context, userID, walletID int64) (domain.Wallet, error) {
	w, err := s.wallets.GetByID(ctx, walletID)
	if err != nil {
		return domain.Wallet{}, err
	}
	if w.UserID != userID {
		return domain.Wallet{}, domain.ErrWalletNotFound
	}
	return w, nil
}

// moveFunc is one of the atomic repository operations (Deposit, Withdraw,
// Transfer). It returns the caller's wallet after the movement.
type moveFunc func(ctx context.Context, txnID int64) (domain.Wallet, error)

// execute records txn as PENDING (or resumes/replays an existing transaction
// with the same idempotency key) and then runs the money movement.
func (s *walletService) execute(ctx context.Context, txn domain.Transaction, move moveFunc, walletID int64) (MovementResult, error) {
	err := s.txns.Create(ctx, &txn)
	switch {
	case errors.Is(err, domain.ErrDuplicateIdempotencyKey):
		existing, err := s.txns.GetByIdempotencyKey(ctx, txn.IdempotencyKey)
		if err != nil {
			return MovementResult{}, err
		}
		if !existing.SameRequest(txn) {
			return MovementResult{}, domain.ErrIdempotencyKeyReused
		}
		if existing.Status != domain.TransactionPending {
			return s.replay(ctx, existing, walletID)
		}
		txn = existing // resume an unfinished transaction
	case err != nil:
		return MovementResult{}, err
	}

	return s.run(ctx, txn, move, walletID)
}

// run executes move, retrying transient failures. When it finally fails, the
// transaction is marked FAILED, unless the request context is gone, in which
// case it stays PENDING so a retry with the same idempotency key can resume it.
func (s *walletService) run(ctx context.Context, txn domain.Transaction, move moveFunc, walletID int64) (MovementResult, error) {
	var err error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			if werr := wait(ctx, time.Duration(attempt)*retryBackoff); werr != nil {
				return MovementResult{}, err
			}
		}

		var w domain.Wallet
		w, err = move(ctx, txn.ID)
		if err == nil {
			txn.Status = domain.TransactionCompleted
			return MovementResult{Transaction: txn, Balance: w.Balance}, nil
		}
		if errors.Is(err, domain.ErrTransactionNotPending) {
			// A concurrent request with the same key finished it first.
			current, gerr := s.txns.GetByIdempotencyKey(ctx, txn.IdempotencyKey)
			if gerr != nil {
				return MovementResult{}, gerr
			}
			return s.replay(ctx, current, walletID)
		}
		if !errors.Is(err, domain.ErrTransient) {
			break
		}
	}

	if ferr := s.txns.MarkFailed(ctx, txn.ID); ferr != nil && !errors.Is(ferr, domain.ErrTransactionNotPending) {
		return MovementResult{}, errors.Join(err, ferr)
	}
	return MovementResult{}, err
}

// replay answers a request whose transaction already reached a final state.
func (s *walletService) replay(ctx context.Context, txn domain.Transaction, walletID int64) (MovementResult, error) {
	switch txn.Status {
	case domain.TransactionCompleted:
		w, err := s.wallets.GetByID(ctx, walletID)
		if err != nil {
			return MovementResult{}, err
		}
		return MovementResult{Transaction: txn, Balance: w.Balance}, nil
	case domain.TransactionFailed:
		return MovementResult{}, domain.ErrTransactionFailed
	default:
		return MovementResult{}, domain.ErrTransactionNotPending
	}
}

func wait(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
