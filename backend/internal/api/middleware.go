package api

import (
	"context"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"csmoments.org/backend/internal/auth"
	"csmoments.org/backend/internal/db"
	"csmoments.org/backend/internal/models"
)

type contextKey int

const userContextKey contextKey = iota

// requireSession wraps a handler so it only runs for requests carrying a
// valid, non-expired session cookie. The authenticated user is attached to
// the request context.
func requireSession(pool *pgxpool.Pool, cookieName string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "unauthenticated", "no session cookie")
			return
		}

		tokenHash := auth.HashSessionToken(cookie.Value)
		user, err := db.GetSessionUser(r.Context(), pool, tokenHash)
		if err != nil {
			if err == db.ErrNotFound {
				writeError(w, http.StatusUnauthorized, "unauthenticated", "session expired or invalid")
				return
			}
			writeError(w, http.StatusInternalServerError, "internal_error", "failed to validate session")
			return
		}

		ctx := context.WithValue(r.Context(), userContextKey, user)
		next(w, r.WithContext(ctx))
	}
}

func userFromContext(ctx context.Context) *models.User {
	u, _ := ctx.Value(userContextKey).(*models.User)
	return u
}
