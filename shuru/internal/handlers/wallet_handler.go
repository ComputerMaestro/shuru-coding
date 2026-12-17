package handlers

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"shuru/internal/application"
	"shuru/internal/domain"
	"shuru/internal/middleware"
	"shuru/pkg/response"
	"shuru/pkg/validator"
)

// IdempotencyKeyHeader must carry a UUID on every money movement request.
const IdempotencyKeyHeader = "Idempotency-Key"

// WalletHandler serves the wallet API.
type WalletHandler struct {
	svc application.WalletService
}

func NewWalletHandler(svc application.WalletService) *WalletHandler {
	return &WalletHandler{svc: svc}
}

// Create handles POST /wallets.
func (h *WalletHandler) Create(w http.ResponseWriter, r *http.Request) error {
	userID, err := authUserID(r)
	if err != nil {
		return err
	}
	wallet, err := h.svc.CreateWallet(r.Context(), userID)
	if err != nil {
		return err
	}
	response.Success(w, http.StatusAccepted, newWalletResponse(wallet))
	return nil
}

// Deposit handles POST /wallets/{id}/deposit.
func (h *WalletHandler) Deposit(w http.ResponseWriter, r *http.Request) error {
	in, err := movementInput(w, r)
	if err != nil {
		return err
	}
	res, err := h.svc.Deposit(r.Context(), in)
	if err != nil {
		return err
	}
	response.Success(w, http.StatusOK, newMovementResponse(in.WalletID, res))
	return nil
}

// Withdraw handles POST /wallets/{id}/withdraw.
func (h *WalletHandler) Withdraw(w http.ResponseWriter, r *http.Request) error {
	in, err := movementInput(w, r)
	if err != nil {
		return err
	}
	res, err := h.svc.Withdraw(r.Context(), in)
	if err != nil {
		return err
	}
	response.Success(w, http.StatusOK, newMovementResponse(in.WalletID, res))
	return nil
}

// Transfer handles POST /wallets/{id}/transfer.
func (h *WalletHandler) Transfer(w http.ResponseWriter, r *http.Request) error {
	base, err := movementBase(r)
	if err != nil {
		return err
	}
	req, err := DecodeAndValidate[transferRequest](w, r)
	if err != nil {
		return err
	}
	base.Amount = req.Amount

	res, err := h.svc.Transfer(r.Context(), application.TransferInput{
		MovementInput:    base,
		ReceiverWalletID: req.ReceiverWalletID,
	})
	if err != nil {
		return err
	}
	response.Success(w, http.StatusOK, newMovementResponse(base.WalletID, res))
	return nil
}

// Balance handles GET /wallets/{id}/balance.
func (h *WalletHandler) Balance(w http.ResponseWriter, r *http.Request) error {
	userID, walletID, err := userAndWallet(r)
	if err != nil {
		return err
	}
	wallet, err := h.svc.GetBalance(r.Context(), userID, walletID)
	if err != nil {
		return err
	}
	response.Success(w, http.StatusOK, balanceResponse{WalletID: wallet.ID, Balance: wallet.Balance})
	return nil
}

// History handles GET /wallets/{id}/history?cursor=<ledger id>.
func (h *WalletHandler) History(w http.ResponseWriter, r *http.Request) error {
	userID, walletID, err := userAndWallet(r)
	if err != nil {
		return err
	}
	cursor, err := cursorParam(r)
	if err != nil {
		return err
	}
	page, err := h.svc.History(r.Context(), userID, walletID, cursor)
	if err != nil {
		return err
	}
	response.Success(w, http.StatusOK, newHistoryResponse(page))
	return nil
}

// movementInput builds the input for deposit and withdraw requests.
func movementInput(w http.ResponseWriter, r *http.Request) (application.MovementInput, error) {
	in, err := movementBase(r)
	if err != nil {
		return in, err
	}
	req, err := DecodeAndValidate[amountRequest](w, r)
	if err != nil {
		return in, err
	}
	in.Amount = req.Amount
	return in, nil
}

// movementBase reads the caller, the wallet id and the idempotency key.
func movementBase(r *http.Request) (application.MovementInput, error) {
	userID, walletID, err := userAndWallet(r)
	if err != nil {
		return application.MovementInput{}, err
	}
	key, err := idempotencyKey(r)
	if err != nil {
		return application.MovementInput{}, err
	}
	return application.MovementInput{UserID: userID, WalletID: walletID, IdempotencyKey: key}, nil
}

func userAndWallet(r *http.Request) (int64, int64, error) {
	userID, err := authUserID(r)
	if err != nil {
		return 0, 0, err
	}
	walletID, err := walletIDParam(r)
	if err != nil {
		return 0, 0, err
	}
	return userID, walletID, nil
}

func authUserID(r *http.Request) (int64, error) {
	userID, ok := middleware.UserIDFrom(r.Context())
	if !ok {
		return 0, domain.NewError(domain.KindUnauthorized, "unauthenticated")
	}
	return userID, nil
}

func walletIDParam(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.NewError(domain.KindInvalidInput, "wallet id must be a positive integer")
	}
	return id, nil
}

func idempotencyKey(r *http.Request) (string, error) {
	key := r.Header.Get(IdempotencyKeyHeader)
	if err := validator.Get().Var(key, "required,uuid"); err != nil {
		return "", domain.NewError(domain.KindInvalidInput, IdempotencyKeyHeader+" header must be a UUID")
	}
	return key, nil
}

func cursorParam(r *http.Request) (int64, error) {
	raw := r.URL.Query().Get("cursor")
	if raw == "" {
		return 0, nil
	}
	cursor, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || cursor <= 0 {
		return 0, domain.NewError(domain.KindInvalidInput, "cursor must be a positive integer")
	}
	return cursor, nil
}
