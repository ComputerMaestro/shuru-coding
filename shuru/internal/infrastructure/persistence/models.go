package persistence

import "shuru/internal/domain"

// GORM row models. They mirror the tables created by the migrations and are
// mapped to/from domain entities so the domain stays free of ORM tags.

type walletModel struct {
	ID      int64 `gorm:"primaryKey"`
	UserID  int64
	Balance int64
}

func (walletModel) TableName() string { return "wallets" }

func (m walletModel) toDomain() domain.Wallet {
	return domain.Wallet{ID: m.ID, UserID: m.UserID, Balance: m.Balance}
}

type transactionModel struct {
	ID             int64 `gorm:"primaryKey"`
	FromWalletID   *int64
	ToWalletID     *int64
	CreatedBy      int64
	Type           string
	Amount         int64
	IdempotencyKey string
	Status         string
}

func (transactionModel) TableName() string { return "transactions" }

func (m transactionModel) toDomain() domain.Transaction {
	return domain.Transaction{
		ID:             m.ID,
		FromWalletID:   m.FromWalletID,
		ToWalletID:     m.ToWalletID,
		CreatedBy:      m.CreatedBy,
		Type:           domain.TransactionType(m.Type),
		Amount:         m.Amount,
		IdempotencyKey: m.IdempotencyKey,
		Status:         domain.TransactionStatus(m.Status),
	}
}

func transactionFromDomain(t domain.Transaction) transactionModel {
	return transactionModel{
		ID:             t.ID,
		FromWalletID:   t.FromWalletID,
		ToWalletID:     t.ToWalletID,
		CreatedBy:      t.CreatedBy,
		Type:           string(t.Type),
		Amount:         t.Amount,
		IdempotencyKey: t.IdempotencyKey,
		Status:         string(t.Status),
	}
}

type ledgerEntryModel struct {
	ID            int64 `gorm:"primaryKey"`
	TransactionID int64
	WalletID      int64
	EntryType     string
	Amount        int64
}

func (ledgerEntryModel) TableName() string { return "ledger_entries" }

func (m ledgerEntryModel) toDomain() domain.LedgerEntry {
	return domain.LedgerEntry{
		ID:            m.ID,
		TransactionID: m.TransactionID,
		WalletID:      m.WalletID,
		EntryType:     domain.LedgerEntryType(m.EntryType),
		Amount:        m.Amount,
	}
}

func ledgerEntryFromDomain(e domain.LedgerEntry) ledgerEntryModel {
	return ledgerEntryModel{
		ID:            e.ID,
		TransactionID: e.TransactionID,
		WalletID:      e.WalletID,
		EntryType:     string(e.EntryType),
		Amount:        e.Amount,
	}
}
