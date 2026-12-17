package handlers_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"shuru/internal/application"
	"shuru/internal/application/mocks"
	"shuru/internal/domain"
	"shuru/internal/handlers"
	"shuru/internal/router"
)

const testKey = "6f1c1f5e-8d4e-4f0a-9a52-0d2f5f6f9c11"

func newWalletServer(t *testing.T) (http.Handler, *mocks.MockWalletService) {
	ctrl := gomock.NewController(t)
	svc := mocks.NewMockWalletService(ctrl)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return router.New(router.Deps{
		Logger: log,
		Health: handlers.NewHealthHandler(application.NewHealthService(fakeHealthRepo{})),
		Wallet: handlers.NewWalletHandler(svc),
	}), svc
}

func completed(typ domain.TransactionType, balance int64) application.MovementResult {
	return application.MovementResult{
		Transaction: domain.Transaction{ID: 7, Type: typ, Amount: 50, Status: domain.TransactionCompleted},
		Balance:     balance,
	}
}

func TestWalletHandler(t *testing.T) {
	depositIn := application.MovementInput{UserID: 1, WalletID: 10, Amount: 50, IdempotencyKey: testKey}

	tests := []struct {
		name       string
		method     string
		path       string
		userID     string
		idemKey    string
		body       string
		setup      func(svc *mocks.MockWalletService)
		wantStatus int
		wantCode   string
	}{
		{
			name: "create wallet returns 202", method: http.MethodPost, path: "/api/v1/wallets", userID: "1",
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().CreateWallet(gomock.Any(), int64(1)).Return(domain.Wallet{ID: 10, UserID: 1}, nil)
			},
			wantStatus: http.StatusAccepted,
		},
		{
			name: "create wallet twice returns 400", method: http.MethodPost, path: "/api/v1/wallets", userID: "1",
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().CreateWallet(gomock.Any(), int64(1)).Return(domain.Wallet{}, domain.ErrWalletAlreadyExists)
			},
			wantStatus: http.StatusBadRequest, wantCode: string(domain.KindInvalidInput),
		},
		{
			name: "missing user header returns 401", method: http.MethodGet, path: "/api/v1/wallets/10/balance",
			wantStatus: http.StatusUnauthorized, wantCode: string(domain.KindUnauthorized),
		},
		{
			name: "non-numeric user header returns 401", method: http.MethodGet, path: "/api/v1/wallets/10/balance", userID: "abc",
			wantStatus: http.StatusUnauthorized, wantCode: string(domain.KindUnauthorized),
		},
		{
			name: "invalid wallet id returns 400", method: http.MethodGet, path: "/api/v1/wallets/x/balance", userID: "1",
			wantStatus: http.StatusBadRequest, wantCode: string(domain.KindInvalidInput),
		},
		{
			name: "missing idempotency key returns 400", method: http.MethodPost, path: "/api/v1/wallets/10/deposit", userID: "1",
			body:       `{"amount":50}`,
			wantStatus: http.StatusBadRequest, wantCode: string(domain.KindInvalidInput),
		},
		{
			name: "non-uuid idempotency key returns 400", method: http.MethodPost, path: "/api/v1/wallets/10/deposit", userID: "1",
			idemKey: "abc", body: `{"amount":50}`,
			wantStatus: http.StatusBadRequest, wantCode: string(domain.KindInvalidInput),
		},
		{
			name: "deposit success", method: http.MethodPost, path: "/api/v1/wallets/10/deposit", userID: "1",
			idemKey: testKey, body: `{"amount":50}`,
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().Deposit(gomock.Any(), depositIn).Return(completed(domain.TransactionDeposit, 150), nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "amount out of range returns 400", method: http.MethodPost, path: "/api/v1/wallets/10/withdraw", userID: "1",
			idemKey: testKey, body: `{"amount":0}`,
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().Withdraw(gomock.Any(), gomock.Any()).Return(application.MovementResult{}, domain.ErrAmountOutOfRange)
			},
			wantStatus: http.StatusBadRequest, wantCode: string(domain.KindInvalidInput),
		},
		{
			name: "insufficient balance returns 400", method: http.MethodPost, path: "/api/v1/wallets/10/withdraw", userID: "1",
			idemKey: testKey, body: `{"amount":50}`,
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().Withdraw(gomock.Any(), gomock.Any()).Return(application.MovementResult{}, domain.ErrInsufficientBalance)
			},
			wantStatus: http.StatusBadRequest, wantCode: string(domain.KindInvalidInput),
		},
		{
			name: "transfer passes receiver", method: http.MethodPost, path: "/api/v1/wallets/10/transfer", userID: "1",
			idemKey: testKey, body: `{"receiver_wallet_id":20,"amount":50}`,
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().Transfer(gomock.Any(), application.TransferInput{MovementInput: depositIn, ReceiverWalletID: 20}).
					Return(completed(domain.TransactionTransfer, 50), nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "transfer without receiver returns 422", method: http.MethodPost, path: "/api/v1/wallets/10/transfer", userID: "1",
			idemKey: testKey, body: `{"amount":50}`,
			wantStatus: http.StatusUnprocessableEntity, wantCode: string(domain.KindValidation),
		},
		{
			name: "wallet not found returns 404", method: http.MethodGet, path: "/api/v1/wallets/10/balance", userID: "1",
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().GetBalance(gomock.Any(), int64(1), int64(10)).Return(domain.Wallet{}, domain.ErrWalletNotFound)
			},
			wantStatus: http.StatusNotFound, wantCode: string(domain.KindNotFound),
		},
		{
			name: "idempotency key reused returns 409", method: http.MethodPost, path: "/api/v1/wallets/10/deposit", userID: "1",
			idemKey: testKey, body: `{"amount":50}`,
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().Deposit(gomock.Any(), gomock.Any()).Return(application.MovementResult{}, domain.ErrIdempotencyKeyReused)
			},
			wantStatus: http.StatusConflict, wantCode: string(domain.KindConflict),
		},
		{
			name: "transient failure returns 503", method: http.MethodPost, path: "/api/v1/wallets/10/deposit", userID: "1",
			idemKey: testKey, body: `{"amount":50}`,
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().Deposit(gomock.Any(), gomock.Any()).Return(application.MovementResult{}, domain.ErrTransient)
			},
			wantStatus: http.StatusServiceUnavailable, wantCode: string(domain.KindUnavailable),
		},
		{
			name: "history passes cursor", method: http.MethodGet, path: "/api/v1/wallets/10/history?cursor=55", userID: "1",
			setup: func(svc *mocks.MockWalletService) {
				svc.EXPECT().History(gomock.Any(), int64(1), int64(10), int64(55)).Return(application.HistoryPage{}, nil)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "invalid cursor returns 400", method: http.MethodGet, path: "/api/v1/wallets/10/history?cursor=-1", userID: "1",
			wantStatus: http.StatusBadRequest, wantCode: string(domain.KindInvalidInput),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, svc := newWalletServer(t)
			if tt.setup != nil {
				tt.setup(svc)
			}

			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			if tt.userID != "" {
				req.Header.Set("X-User-ID", tt.userID)
			}
			if tt.idemKey != "" {
				req.Header.Set("Idempotency-Key", tt.idemKey)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			var body struct {
				Error *struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body %q: %v", rec.Body.String(), err)
			}
			if tt.wantCode == "" && body.Error != nil {
				t.Fatalf("unexpected error body: %s", rec.Body.String())
			}
			if tt.wantCode != "" && (body.Error == nil || body.Error.Code != tt.wantCode) {
				t.Fatalf("error code mismatch, want %s; body: %s", tt.wantCode, rec.Body.String())
			}
		})
	}
}
