package handlers

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
)

// UsersHandler manages accounts. Every route is Plant Manager only (enforced in the router).
type UsersHandler struct {
	Pool *pgxpool.Pool
}

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,40}$`)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (h *UsersHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.Pool.Query(r.Context(),
		`SELECT id, username, full_name, role, is_active, created_at FROM users ORDER BY is_active DESC, full_name`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load users")
		return
	}
	defer rows.Close()
	out := []UserDTO{}
	for rows.Next() {
		var u UserDTO
		if err := rows.Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.IsActive, &u.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load users")
			return
		}
		out = append(out, u)
	}
	httpx.JSON(w, http.StatusOK, out)
}

type createUserRequest struct {
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	Password string `json:"password"`
}

func (h *UsersHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	var req createUserRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	username := normalizeUsername(req.Username)
	fullName := strings.TrimSpace(req.FullName)
	switch {
	case !usernamePattern.MatchString(username):
		httpx.FieldError(w, http.StatusUnprocessableEntity, "username", "username 3-40 karakter: huruf kecil, angka, titik, strip, atau garis bawah")
		return
	case fullName == "":
		httpx.FieldError(w, http.StatusUnprocessableEntity, "full_name", "nama lengkap wajib diisi")
		return
	case !auth.ValidRole(req.Role):
		httpx.FieldError(w, http.StatusUnprocessableEntity, "role", "peran tidak dikenal")
		return
	case len(req.Password) < auth.MinPasswordLength:
		httpx.FieldError(w, http.StatusUnprocessableEntity, "password", "password minimal 8 karakter")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not create user")
		return
	}

	var created UserDTO
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		err := tx.QueryRow(r.Context(),
			`INSERT INTO users (username, full_name, password_hash, role) VALUES ($1, $2, $3, $4)
			 RETURNING id, username, full_name, role, is_active, created_at`,
			username, fullName, hash, req.Role,
		).Scan(&created.ID, &created.Username, &created.FullName, &created.Role, &created.IsActive, &created.CreatedAt)
		return store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "user", EntityID: username,
			New: map[string]any{"username": username, "full_name": fullName, "role": req.Role}}, err
	})
	if err != nil {
		if isUniqueViolation(err) {
			httpx.FieldError(w, http.StatusConflict, "username", "username sudah dipakai")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "could not create user")
		return
	}
	httpx.JSON(w, http.StatusCreated, created)
}

type updateUserRequest struct {
	FullName *string `json:"full_name"`
	Role     *string `json:"role"`
	IsActive *bool   `json:"is_active"`
}

func (h *UsersHandler) Update(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "user not found")
		return
	}
	var req updateUserRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	if req.FullName == nil && req.Role == nil && req.IsActive == nil {
		httpx.Error(w, http.StatusBadRequest, "nothing to update")
		return
	}
	if req.Role != nil && !auth.ValidRole(*req.Role) {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "role", "peran tidak dikenal")
		return
	}
	if req.FullName != nil && strings.TrimSpace(*req.FullName) == "" {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "full_name", "nama lengkap wajib diisi")
		return
	}
	// A manager cannot lock themselves out by changing their own role or deactivating themselves.
	if id == actor.ID && (req.Role != nil || (req.IsActive != nil && !*req.IsActive)) {
		httpx.Error(w, http.StatusConflict, "tidak bisa menonaktifkan atau mengubah peran akun sendiri")
		return
	}

	var updated UserDTO
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var before UserDTO
		if err := tx.QueryRow(r.Context(),
			`SELECT id, username, full_name, role, is_active, created_at FROM users WHERE id = $1 FOR UPDATE`, id,
		).Scan(&before.ID, &before.Username, &before.FullName, &before.Role, &before.IsActive, &before.CreatedAt); err != nil {
			return store.AuditEntry{}, err
		}
		after := before
		if req.FullName != nil {
			after.FullName = strings.TrimSpace(*req.FullName)
		}
		if req.Role != nil {
			after.Role = *req.Role
		}
		if req.IsActive != nil {
			after.IsActive = *req.IsActive
		}
		if err := tx.QueryRow(r.Context(),
			`UPDATE users SET full_name = $1, role = $2, is_active = $3 WHERE id = $4
			 RETURNING id, username, full_name, role, is_active, created_at`,
			after.FullName, after.Role, after.IsActive, id,
		).Scan(&updated.ID, &updated.Username, &updated.FullName, &updated.Role, &updated.IsActive, &updated.CreatedAt); err != nil {
			return store.AuditEntry{}, err
		}
		oldVals, newVals := map[string]any{}, map[string]any{}
		if before.FullName != after.FullName {
			oldVals["full_name"], newVals["full_name"] = before.FullName, after.FullName
		}
		if before.Role != after.Role {
			oldVals["role"], newVals["role"] = before.Role, after.Role
		}
		if before.IsActive != after.IsActive {
			oldVals["is_active"], newVals["is_active"] = before.IsActive, after.IsActive
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "update", Entity: "user", EntityID: before.Username,
			Old: oldVals, New: newVals}, nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, "user not found")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "could not update user")
		return
	}
	httpx.JSON(w, http.StatusOK, updated)
}

type resetPasswordRequest struct {
	NewPassword string `json:"new_password"`
}

func (h *UsersHandler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "user not found")
		return
	}
	var req resetPasswordRequest
	if !httpx.Decode(w, r, &req) {
		return
	}
	if len(req.NewPassword) < auth.MinPasswordLength {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "new_password", "password minimal 8 karakter")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not reset password")
		return
	}
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var username string
		if err := tx.QueryRow(r.Context(),
			`UPDATE users SET password_hash = $1 WHERE id = $2 RETURNING username`, hash, id).Scan(&username); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "update", Entity: "user", EntityID: username,
			New: map[string]any{"password": "reset"}}, nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, "user not found")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "could not reset password")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
