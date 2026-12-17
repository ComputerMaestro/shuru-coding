// Package router declares the HTTP routes and middleware stack.
package router

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"shuru/internal/handlers"
	"shuru/internal/middleware"
)

// Deps are the handlers and settings the router needs; built in main.
type Deps struct {
	Logger         *slog.Logger
	RequestTimeout time.Duration
	Health         *handlers.HealthHandler
	Wallet         *handlers.WalletHandler
}

// New builds the chi router.
func New(d Deps) http.Handler {
	r := chi.NewRouter()

	r.Use(chimw.RequestID)
	r.Use(chimw.RealIP)
	r.Use(middleware.RequestLogger(d.Logger))
	r.Use(middleware.Recoverer(d.Logger))
	if d.RequestTimeout > 0 {
		r.Use(chimw.Timeout(d.RequestTimeout))
	}

	r.NotFound(handlers.NotFound(d.Logger))
	r.MethodNotAllowed(handlers.MethodNotAllowed(d.Logger))

	wrap := func(h handlers.HandlerFunc) http.HandlerFunc { return handlers.Wrap(d.Logger, h) }

	r.Get("/health", wrap(d.Health.Health))
	r.Get("/ready", wrap(d.Health.Ready))

	r.Route("/api/v1", func(r chi.Router) {
		r.Use(middleware.MockAuth)

		r.Route("/wallets", func(r chi.Router) {
			r.Post("/", wrap(d.Wallet.Create))
			r.Post("/{id}/deposit", wrap(d.Wallet.Deposit))
			r.Post("/{id}/withdraw", wrap(d.Wallet.Withdraw))
			r.Post("/{id}/transfer", wrap(d.Wallet.Transfer))
			r.Get("/{id}/balance", wrap(d.Wallet.Balance))
			r.Get("/{id}/history", wrap(d.Wallet.History))
		})
	})

	return r
}
