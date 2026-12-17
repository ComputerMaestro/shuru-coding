// Command api is the composition root: it loads configuration, builds every
// dependency, wires them together and runs the HTTP server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"shuru/internal/application"
	"shuru/internal/config"
	"shuru/internal/handlers"
	"shuru/internal/infrastructure/database"
	"shuru/internal/infrastructure/persistence"
	"shuru/internal/router"
	"shuru/pkg/logger"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Config & logging.
	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
	log := logger.New(cfg.Log.Level, cfg.Log.Format).With(
		slog.String("app", cfg.App.Name),
		slog.String("env", cfg.App.Env),
	)
	slog.SetDefault(log)

	// Infrastructure.
	db, err := database.NewPostgres(ctx, cfg.Database)
	if err != nil {
		return err
	}
	defer func() {
		if err := database.Close(db); err != nil {
			log.Error("close database", slog.String("error", err.Error()))
			return
		}
		log.Info("database connection closed")
	}()
	log.Info("connected to postgres", slog.String("host", cfg.Database.Host), slog.String("db", cfg.Database.Name))

	if err := database.Migrate(cfg.Database.DSN()); err != nil {
		return err
	}
	log.Info("database migrations applied")

	// Repositories → application → handlers.
	healthRepo := persistence.NewHealthRepository(db)
	healthSvc := application.NewHealthService(healthRepo)
	healthHandler := handlers.NewHealthHandler(healthSvc)

	walletSvc := application.NewWalletService(
		persistence.NewWalletRepository(db),
		persistence.NewTransactionRepository(db),
		persistence.NewLedgerRepository(db),
	)
	walletHandler := handlers.NewWalletHandler(walletSvc)

	// Router & server.
	h := router.New(router.Deps{
		Logger:         log,
		RequestTimeout: cfg.Server.RequestTimeout,
		Health:         healthHandler,
		Wallet:         walletHandler,
	})

	srv := &http.Server{
		Addr:         fmt.Sprintf(":%d", cfg.Server.Port),
		Handler:      h,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
		ErrorLog:     slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("http server listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		log.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	log.Info("http server stopped")
	return nil
}
