package handlers

import (
	"log/slog"
	"net/http"

	chimw "github.com/go-chi/chi/v5/middleware"

	"shuru/internal/domain"
	"shuru/pkg/response"
)

// HandlerFunc is an HTTP handler that returns an error instead of writing it.
type HandlerFunc func(w http.ResponseWriter, r *http.Request) error

// Wrap adapts a HandlerFunc to http.HandlerFunc, routing every returned error
// through the central error handler.
func Wrap(log *slog.Logger, h HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			WriteError(w, r, log, err)
		}
	}
}

// WriteError is the single place that turns errors into HTTP responses.
// Known *domain.AppError values map to their status; anything else becomes
// a 500 whose cause is logged but never exposed to the client.
func WriteError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	reqID := chimw.GetReqID(r.Context())

	appErr, ok := domain.AsAppError(err)
	if !ok {
		appErr = domain.WrapError(domain.KindInternal, "internal server error", err)
	}

	status := appErr.Status()
	attrs := []any{
		slog.String("request_id", reqID),
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Int("status", status),
		slog.String("error", err.Error()),
	}
	if status >= http.StatusInternalServerError {
		log.Error("request failed", attrs...)
	} else {
		log.Warn("request rejected", attrs...)
	}

	msg := appErr.Message
	if appErr.Kind == domain.KindInternal {
		msg = "internal server error"
	}
	response.Error(w, status, response.ErrorBody{
		Code:      string(appErr.Kind),
		Message:   msg,
		Details:   appErr.Details,
		RequestID: reqID,
	})
}

// NotFound renders the standard error envelope for unknown routes.
func NotFound(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, log, domain.NewError(domain.KindNotFound, "resource not found"))
	}
}

// MethodNotAllowed renders the standard error envelope for wrong methods.
func MethodNotAllowed(log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		response.Error(w, http.StatusMethodNotAllowed, response.ErrorBody{
			Code:      "METHOD_NOT_ALLOWED",
			Message:   "method not allowed",
			RequestID: chimw.GetReqID(r.Context()),
		})
	}
}
