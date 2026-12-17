package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"shuru/internal/application"
	"shuru/internal/domain"
	"shuru/internal/handlers"
	"shuru/internal/router"
)

type fakeHealthRepo struct{ err error }

func (f fakeHealthRepo) Ping(context.Context) error { return f.err }

func newServer(repoErr error) http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := application.NewHealthService(fakeHealthRepo{err: repoErr})
	return router.New(router.Deps{
		Logger: log,
		Health: handlers.NewHealthHandler(svc),
	})
}

type envelope struct {
	Data  *domain.HealthStatus `json:"data"`
	Error *struct {
		Code      string            `json:"code"`
		Message   string            `json:"message"`
		Details   map[string]string `json:"details"`
		RequestID string            `json:"request_id"`
	} `json:"error"`
}

func do(t *testing.T, h http.Handler, path string) (*httptest.ResponseRecorder, envelope) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("content-type = %q", ct)
	}
	var body envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return rec, body
}

func TestHealth(t *testing.T) {
	// Liveness must not depend on the database.
	rec, body := do(t, newServer(errors.New("db down")), "/health")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body.Data == nil || body.Data.Status != domain.StatusOK {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestReady_DatabaseUp(t *testing.T) {
	rec, body := do(t, newServer(nil), "/ready")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if body.Data == nil || body.Data.Status != domain.StatusOK || body.Data.Components["database"] != domain.StatusUp {
		t.Fatalf("unexpected body: %s", rec.Body.String())
	}
}

func TestReady_DatabaseDown(t *testing.T) {
	rec, body := do(t, newServer(errors.New("connection refused")), "/ready")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if body.Error == nil {
		t.Fatalf("expected error envelope, got: %s", rec.Body.String())
	}
	if body.Error.Code != string(domain.KindUnavailable) {
		t.Errorf("code = %q, want %q", body.Error.Code, domain.KindUnavailable)
	}
	if body.Error.Details["database"] != domain.StatusDown {
		t.Errorf("details = %v, want database=down", body.Error.Details)
	}
	if body.Error.RequestID == "" {
		t.Error("expected request_id in error body")
	}
}
