package httpx

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

type ctxKey int

const (
	userIDKey ctxKey = iota
	localeKey
)

// TokenVerifier validates an access token and returns the user id it was issued to.
type TokenVerifier interface {
	VerifyAccessToken(token string) (userID uuid.UUID, locale string, err error)
}

// RequireAuth rejects requests without a valid "Authorization: Bearer <token>" header.
// EventSource cannot set headers, so an access_token query parameter is accepted for GET SSE endpoints.
func RequireAuth(v TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok && r.Method == http.MethodGet {
				token = r.URL.Query().Get("access_token")
			}
			if token == "" {
				Error(w, r, ErrUnauthorized)
				return
			}
			uid, locale, err := v.VerifyAccessToken(token)
			if err != nil {
				Error(w, r, ErrUnauthorized)
				return
			}
			ctx := context.WithValue(r.Context(), userIDKey, uid)
			ctx = context.WithValue(ctx, localeKey, locale)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// UserID returns the authenticated user id; it panics if RequireAuth did not run (programming error).
func UserID(ctx context.Context) uuid.UUID {
	id, ok := ctx.Value(userIDKey).(uuid.UUID)
	if !ok {
		panic("httpx.UserID called without RequireAuth middleware")
	}
	return id
}

// OptionalUserID returns the user id when present.
func OptionalUserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey).(uuid.UUID)
	return id, ok
}

// Locale returns the user's UI/output language ("en" or "id").
func Locale(ctx context.Context) string {
	if l, ok := ctx.Value(localeKey).(string); ok && l != "" {
		return l
	}
	return "en"
}

// WithUser is used by tests and workers to build a context that looks authenticated.
func WithUser(ctx context.Context, userID uuid.UUID, locale string) context.Context {
	ctx = context.WithValue(ctx, userIDKey, userID)
	return context.WithValue(ctx, localeKey, locale)
}
