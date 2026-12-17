package middleware

import (
	"context"
	"net/http"
	"strconv"

	chimw "github.com/go-chi/chi/v5/middleware"

	"shuru/internal/domain"
	"shuru/pkg/response"
)

// UserIDHeader carries the caller's user id for MockAuth.
const UserIDHeader = "X-User-ID"

type userIDKey struct{}

// MockAuth is a stand-in for real authentication: it trusts the user id sent
// in the X-User-ID header. A missing or non-positive id is rejected with 401.
func MockAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, err := strconv.ParseInt(r.Header.Get(UserIDHeader), 10, 64)
		if err != nil || userID <= 0 {
			response.Error(w, http.StatusUnauthorized, response.ErrorBody{
				Code:      string(domain.KindUnauthorized),
				Message:   "missing or invalid " + UserIDHeader + " header",
				RequestID: chimw.GetReqID(r.Context()),
			})
			return
		}
		ctx := context.WithValue(r.Context(), userIDKey{}, userID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// UserIDFrom returns the authenticated user id stored by MockAuth.
func UserIDFrom(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey{}).(int64)
	return id, ok
}
