package domain

// LedgerEntryType is the direction of a ledger entry for a wallet.
type LedgerEntryType string

const (
	LedgerDebit  LedgerEntryType = "DEBIT"
	LedgerCredit LedgerEntryType = "CREDIT"
)

// LedgerEntry records one balance change of a wallet caused by a transaction.
type LedgerEntry struct {
	ID            int64
	TransactionID int64
	WalletID      int64
	EntryType     LedgerEntryType
	Amount        int64
}
