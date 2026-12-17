package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	chimw "github.com/go-chi/chi/v5/middleware"

	"shuru/pkg/response"
)

// Recoverer turns panics into a logged, JSON-formatted 500 response.
func Recoverer(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler {
					panic(rec)
				}
				reqID := chimw.GetReqID(r.Context())
				log.Error("panic recovered",
					slog.String("request_id", reqID),
					slog.String("panic", fmt.Sprint(rec)),
					slog.String("stack", string(debug.Stack())),
				)
				response.Error(w, http.StatusInternalServerError, response.ErrorBody{
					Code:      "INTERNAL_ERROR",
					Message:   "internal server error",
					RequestID: reqID,
				})
			}()
			next.ServeHTTP(w, r)
		})
	}
}
