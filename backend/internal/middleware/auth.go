// Package middleware holds HTTP middleware: authentication and role checks.
package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/httpx"
)

// User is the authenticated user attached to the request context.
type User struct {
	ID       int64
	Username string
	FullName string
	Role     string
}

type ctxKey struct{}

// CurrentUser returns the authenticated user, or nil outside an authenticated route.
func CurrentUser(ctx context.Context) *User {
	u, _ := ctx.Value(ctxKey{}).(*User)
	return u
}

// WithUser attaches a user to a context. Used by Authenticate and by tests.
func WithUser(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// Authenticate validates the Bearer token and loads the user from the database on every request,
// so deactivating an account or changing its role takes effect immediately rather than at token expiry.
func Authenticate(pool *pgxpool.Pool, secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			token, ok := strings.CutPrefix(h, "Bearer ")
			if !ok || token == "" {
				httpx.Error(w, http.StatusUnauthorized, "login required")
				return
			}
			claims, err := auth.ParseToken(secret, token)
			if err != nil {
				httpx.Error(w, http.StatusUnauthorized, "session expired, please log in again")
				return
			}
			u := &User{}
			var active bool
			err = pool.QueryRow(r.Context(),
				`SELECT id, username, full_name, role, is_active FROM users WHERE id = $1`, claims.UserID,
			).Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &active)
			if err != nil || !active {
				httpx.Error(w, http.StatusUnauthorized, "session expired, please log in again")
				return
			}
			next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), u)))
		})
	}
}

// RequireRole allows only the listed roles; everyone else gets 403. It must run after Authenticate.
// The UI hides what a role may not use, but this is what actually enforces it.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			u := CurrentUser(r.Context())
			if u == nil {
				httpx.Error(w, http.StatusUnauthorized, "login required")
				return
			}
			if !allowed[u.Role] {
				httpx.Error(w, http.StatusForbidden, "you do not have access to this")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
