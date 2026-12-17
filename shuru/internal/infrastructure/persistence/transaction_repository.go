package persistence

import (
	"context"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"shuru/internal/domain"
	"shuru/internal/repository"
)

type transactionRepository struct {
	db *gorm.DB
}

// NewTransactionRepository returns a GORM-backed repository.TransactionRepository.
func NewTransactionRepository(db *gorm.DB) repository.TransactionRepository {
	return &transactionRepository{db: db}
}

func (r *transactionRepository) Create(ctx context.Context, txn *domain.Transaction) error {
	m := transactionFromDomain(*txn)
	m.ID = 0
	m.Status = string(domain.TransactionPending)
	if err := r.db.WithContext(ctx).Create(&m).Error; err != nil {
		return mapError(err)
	}
	txn.ID = m.ID
	txn.Status = domain.TransactionPending
	return nil
}

func (r *transactionRepository) GetByIdempotencyKey(ctx context.Context, key string) (domain.Transaction, error) {
	var m transactionModel
	res := r.db.WithContext(ctx).Where("idempotency_key = ?", key).Limit(1).Find(&m)
	if res.Error != nil {
		return domain.Transaction{}, mapError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.Transaction{}, domain.ErrTransactionNotFound
	}
	return m.toDomain(), nil
}

// Deposit: lock txn and wallet, credit the wallet, write the CREDIT ledger
// entry and complete the transaction in one database transaction.
func (r *transactionRepository) Deposit(ctx context.Context, txnID int64) (domain.Wallet, error) {
	var wallet domain.Wallet
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txn, err := lockPendingTxn(tx, txnID, domain.TransactionDeposit)
		if err != nil {
			return err
		}
		wallets, err := lockWallets(tx, *txn.ToWalletID)
		if err != nil {
			return err
		}

		wallet = wallets[*txn.ToWalletID]
		wallet.Credit(txn.Amount)
		if err := saveBalance(tx, wallet); err != nil {
			return err
		}
		if err := insertLedger(tx, ledgerEntry(txn, wallet.ID, domain.LedgerCredit)); err != nil {
			return err
		}
		return completeTxn(tx, txn.ID)
	})
	if err != nil {
		return domain.Wallet{}, mapError(err)
	}
	return wallet, nil
}

// Withdraw: lock txn and wallet, debit the wallet, write the DEBIT ledger
// entry and complete the transaction in one database transaction.
func (r *transactionRepository) Withdraw(ctx context.Context, txnID int64) (domain.Wallet, error) {
	var wallet domain.Wallet
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txn, err := lockPendingTxn(tx, txnID, domain.TransactionWithdraw)
		if err != nil {
			return err
		}
		wallets, err := lockWallets(tx, *txn.FromWalletID)
		if err != nil {
			return err
		}

		wallet = wallets[*txn.FromWalletID]
		if err := wallet.Debit(txn.Amount); err != nil {
			return err
		}
		if err := saveBalance(tx, wallet); err != nil {
			return err
		}
		if err := insertLedger(tx, ledgerEntry(txn, wallet.ID, domain.LedgerDebit)); err != nil {
			return err
		}
		return completeTxn(tx, txn.ID)
	})
	if err != nil {
		return domain.Wallet{}, mapError(err)
	}
	return wallet, nil
}

// Transfer: lock txn and both wallets (in id order, so concurrent opposite
// transfers cannot deadlock), debit the sender, credit the receiver, write
// both ledger entries and complete the transaction in one database transaction.
func (r *transactionRepository) Transfer(ctx context.Context, txnID int64) (domain.Wallet, error) {
	var sender domain.Wallet
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txn, err := lockPendingTxn(tx, txnID, domain.TransactionTransfer)
		if err != nil {
			return err
		}
		wallets, err := lockWallets(tx, *txn.FromWalletID, *txn.ToWalletID)
		if err != nil {
			return err
		}

		sender = wallets[*txn.FromWalletID]
		receiver := wallets[*txn.ToWalletID]
		if err := sender.Debit(txn.Amount); err != nil {
			return err
		}
		receiver.Credit(txn.Amount)

		if err := saveBalance(tx, sender); err != nil {
			return err
		}
		if err := saveBalance(tx, receiver); err != nil {
			return err
		}
		if err := insertLedger(tx,
			ledgerEntry(txn, sender.ID, domain.LedgerDebit),
			ledgerEntry(txn, receiver.ID, domain.LedgerCredit),
		); err != nil {
			return err
		}
		return completeTxn(tx, txn.ID)
	})
	if err != nil {
		return domain.Wallet{}, mapError(err)
	}
	return sender, nil
}

func (r *transactionRepository) MarkFailed(ctx context.Context, txnID int64) error {
	res := r.db.WithContext(ctx).
		Model(&transactionModel{}).
		Where("id = ? AND status = ?", txnID, string(domain.TransactionPending)).
		Update("status", string(domain.TransactionFailed))
	if res.Error != nil {
		return mapError(res.Error)
	}
	if res.RowsAffected == 0 {
		return domain.ErrTransactionNotPending
	}
	return nil
}

// lockPendingTxn locks the transaction row and checks it is a PENDING
// transaction of the expected type.
func lockPendingTxn(tx *gorm.DB, id int64, want domain.TransactionType) (domain.Transaction, error) {
	var m transactionModel
	res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).Limit(1).Find(&m)
	if res.Error != nil {
		return domain.Transaction{}, res.Error
	}
	if res.RowsAffected == 0 {
		return domain.Transaction{}, domain.ErrTransactionNotFound
	}

	txn := m.toDomain()
	if txn.Type != want {
		return domain.Transaction{}, domain.NewError(domain.KindInternal,
			fmt.Sprintf("transaction %d is %s, not %s", id, txn.Type, want))
	}
	if txn.Status != domain.TransactionPending {
		return domain.Transaction{}, domain.ErrTransactionNotPending
	}
	return txn, nil
}

// lockWallets locks the given wallet rows in ascending id order and returns
// them keyed by id. It fails with ErrWalletNotFound if any is missing.
func lockWallets(tx *gorm.DB, ids ...int64) (map[int64]domain.Wallet, error) {
	var rows []walletModel
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ?", ids).
		Order("id").
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) != len(ids) {
		return nil, domain.ErrWalletNotFound
	}

	wallets := make(map[int64]domain.Wallet, len(rows))
	for _, row := range rows {
		wallets[row.ID] = row.toDomain()
	}
	return wallets, nil
}

func saveBalance(tx *gorm.DB, w domain.Wallet) error {
	return tx.Model(&walletModel{}).Where("id = ?", w.ID).Update("balance", w.Balance).Error
}

func insertLedger(tx *gorm.DB, entries ...domain.LedgerEntry) error {
	rows := make([]ledgerEntryModel, 0, len(entries))
	for _, e := range entries {
		rows = append(rows, ledgerEntryFromDomain(e))
	}
	return tx.Create(&rows).Error
}

func completeTxn(tx *gorm.DB, id int64) error {
	res := tx.Model(&transactionModel{}).
		Where("id = ? AND status = ?", id, string(domain.TransactionPending)).
		Update("status", string(domain.TransactionCompleted))
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return domain.ErrTransactionNotPending
	}
	return nil
}

func ledgerEntry(txn domain.Transaction, walletID int64, typ domain.LedgerEntryType) domain.LedgerEntry {
	return domain.LedgerEntry{
		TransactionID: txn.ID,
		WalletID:      walletID,
		EntryType:     typ,
		Amount:        txn.Amount,
	}
}
