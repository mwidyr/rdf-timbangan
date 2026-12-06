package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
)

// UserDTO is the user shape returned by the API. It never includes the password hash.
type UserDTO struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

type AuthHandler struct {
	Pool      *pgxpool.Pool
	JWTSecret string
}

// dummyHash lets a login for an unknown username spend the same time as a real one, so response
// time does not reveal which usernames exist.
var dummyHash, _ = auth.HashPassword("not-a-real-password")

func normalizeUsername(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	username := normalizeUsername(req.Username)

	var u UserDTO
	var hash string
	err := h.Pool.QueryRow(r.Context(),
		`SELECT id, username, full_name, role, is_active, created_at, password_hash FROM users WHERE lower(username) = $1`,
		username,
	).Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.IsActive, &u.CreatedAt, &hash)
	found := err == nil
	if !found {
		hash = dummyHash
	}
	passwordOK := auth.CheckPassword(hash, req.Password)

	if !found || !u.IsActive || !passwordOK {
		// One message for every failure cause: do not reveal whether the account exists or is disabled.
		var uid *int64
		if found {
			uid = &u.ID
		}
		_ = store.InsertAudit(r.Context(), h.Pool, store.AuditEntry{
			UserID: uid, Action: "login", Entity: "user", EntityID: username,
			New: map[string]any{"success": false},
		})
		httpx.Error(w, http.StatusUnauthorized, "username atau password salah")
		return
	}

	token, err := auth.SignToken(h.JWTSecret, u.ID, u.Role)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not create session")
		return
	}
	_ = store.InsertAudit(r.Context(), h.Pool, store.AuditEntry{
		UserID: &u.ID, Action: "login", Entity: "user", EntityID: u.Username,
		New: map[string]any{"success": true},
	})
	httpx.JSON(w, http.StatusOK, map[string]any{"token": token, "user": u})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	cu := middleware.CurrentUser(r.Context())
	var u UserDTO
	err := h.Pool.QueryRow(r.Context(),
		`SELECT id, username, full_name, role, is_active, created_at FROM users WHERE id = $1`, cu.ID,
	).Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.IsActive, &u.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "login required")
		return
	}
	httpx.JSON(w, http.StatusOK, u)
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	cu := middleware.CurrentUser(r.Context())
	var req changePasswordRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	if len(req.NewPassword) < auth.MinPasswordLength {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "new_password", "password minimal 8 karakter")
		return
	}
	var hash string
	if err := h.Pool.QueryRow(r.Context(), `SELECT password_hash FROM users WHERE id = $1`, cu.ID).Scan(&hash); err != nil {
		httpx.Error(w, http.StatusUnauthorized, "login required")
		return
	}
	if !auth.CheckPassword(hash, req.CurrentPassword) {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "current_password", "password saat ini salah")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not update password")
		return
	}
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		_, err := tx.Exec(r.Context(), `UPDATE users SET password_hash = $1 WHERE id = $2`, newHash, cu.ID)
		// The audit row records that the password changed, never the password or its hash.
		return store.AuditEntry{UserID: &cu.ID, Action: "update", Entity: "user", EntityID: cu.Username,
			New: map[string]any{"password": "changed"}}, err
	})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not update password")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// BootstrapAdmin creates the first Plant Manager from ADMIN_USERNAME / ADMIN_PASSWORD when the
// users table is empty. It does nothing once any user exists, so the env values can be removed
// after the first start. Returns true when it created the account.
func BootstrapAdmin(ctx context.Context, pool *pgxpool.Pool, username, password string) (bool, error) {
	username = normalizeUsername(username)
	if username == "" || password == "" {
		return false, nil
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return false, err
	}
	err = store.WithAudit(ctx, pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var id int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1, $2, $3, $4) RETURNING id`,
			username, "Administrator", hash, auth.RolePlantManager).Scan(&id); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{Action: "create", Entity: "user", EntityID: username,
			New: map[string]any{"username": username, "role": auth.RolePlantManager, "bootstrap": true}}, nil
	})
	return err == nil, err
}
