package handlers

import (
	"shuru/internal/application"
	"shuru/internal/domain"
)

// Request bodies. The amount range (1–100000) is a domain rule and is
// validated by the service so it returns 400 as the spec requires.

type amountRequest struct {
	Amount int64 `json:"amount"`
}

type transferRequest struct {
	ReceiverWalletID int64 `json:"receiver_wallet_id" validate:"required,gt=0"`
	Amount           int64 `json:"amount"`
}

// Response bodies.

type walletResponse struct {
	ID      int64 `json:"id"`
	UserID  int64 `json:"user_id"`
	Balance int64 `json:"balance"`
}

func newWalletResponse(w domain.Wallet) walletResponse {
	return walletResponse{ID: w.ID, UserID: w.UserID, Balance: w.Balance}
}

type movementResponse struct {
	TransactionID    int64  `json:"transaction_id"`
	Type             string `json:"type"`
	Status           string `json:"status"`
	Amount           int64  `json:"amount"`
	WalletID         int64  `json:"wallet_id"`
	ReceiverWalletID *int64 `json:"receiver_wallet_id,omitempty"`
	Balance          int64  `json:"balance"`
}

func newMovementResponse(walletID int64, res application.MovementResult) movementResponse {
	txn := res.Transaction
	out := movementResponse{
		TransactionID: txn.ID,
		Type:          string(txn.Type),
		Status:        string(txn.Status),
		Amount:        txn.Amount,
		WalletID:      walletID,
		Balance:       res.Balance,
	}
	if txn.Type == domain.TransactionTransfer {
		out.ReceiverWalletID = txn.ToWalletID
	}
	return out
}

type balanceResponse struct {
	WalletID int64 `json:"wallet_id"`
	Balance  int64 `json:"balance"`
}

type ledgerEntryResponse struct {
	ID            int64  `json:"id"`
	TransactionID int64  `json:"transaction_id"`
	EntryType     string `json:"entry_type"`
	Amount        int64  `json:"amount"`
}

type historyResponse struct {
	Entries    []ledgerEntryResponse `json:"entries"`
	NextCursor *int64                `json:"next_cursor"`
}

func newHistoryResponse(page application.HistoryPage) historyResponse {
	out := historyResponse{Entries: make([]ledgerEntryResponse, 0, len(page.Entries))}
	for _, e := range page.Entries {
		out.Entries = append(out.Entries, ledgerEntryResponse{
			ID:            e.ID,
			TransactionID: e.TransactionID,
			EntryType:     string(e.EntryType),
			Amount:        e.Amount,
		})
	}
	if page.NextCursor > 0 {
		out.NextCursor = &page.NextCursor
	}
	return out
}
