package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/config"
	"timbangan/internal/db"
	"timbangan/internal/handlers"
	"timbangan/internal/server"
	"timbangan/internal/testutil"
	"timbangan/internal/timeutil"
	"timbangan/migrations"
)

const testPassword = "password-123"

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router http.Handler
	// now is the clock the application sees; tests move it to test the edit windows.
	now time.Time
}

// defaultNow is the pinned "current time" of tests: Thursday 12 Nov 2026, 18:00 in Jakarta.
var defaultNow = time.Date(2026, 11, 12, 18, 0, 0, 0, timeutil.Location)

func newEnv(t *testing.T) *env {
	pool := testutil.NewPool(t)
	e := &env{t: t, pool: pool, now: defaultNow}
	e.router = server.NewRouterWithClock(pool, config.Config{JWTSecret: "test-secret"}, func() time.Time { return e.now })
	return e
}

func (e *env) seedUser(username, role string, active bool) int64 {
	e.t.Helper()
	hash, err := auth.HashPassword(testPassword)
	if err != nil {
		e.t.Fatal(err)
	}
	var id int64
	err = e.pool.QueryRow(context.Background(),
		`INSERT INTO users (username, full_name, password_hash, role, is_active) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		username, strings.ToUpper(username), hash, role, active).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

type resp struct {
	Code   int
	Body   []byte
	Header http.Header
}

func (r resp) JSON(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.Body, &m); err != nil {
		t.Fatalf("not a JSON object: %s", r.Body)
	}
	return m
}

func (e *env) do(method, path, token string, body any) resp {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return resp{Code: rec.Code, Body: rec.Body.Bytes(), Header: rec.Header()}
}

func (e *env) login(username, password string) resp {
	return e.do("POST", "/api/auth/login", "", map[string]string{"username": username, "password": password})
}

func (e *env) token(username string) string {
	e.t.Helper()
	r := e.login(username, testPassword)
	if r.Code != 200 {
		e.t.Fatalf("login %s failed: %d %s", username, r.Code, r.Body)
	}
	return r.JSON(e.t)["token"].(string)
}

func (e *env) auditCount(where string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM audit_logs WHERE "+where, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// A-01, A-02
func TestLogin(t *testing.T) {
	e := newEnv(t)
	e.seedUser("budi", auth.RolePlantHead, true)
	e.seedUser("gone", auth.RoleViewer, false)

	ok := e.login("budi", testPassword)
	if ok.Code != 200 {
		t.Fatalf("valid login: %d %s", ok.Code, ok.Body)
	}
	body := ok.JSON(t)
	if body["token"] == "" || body["user"].(map[string]any)["role"] != auth.RolePlantHead {
		t.Errorf("unexpected login response: %s", ok.Body)
	}
	if strings.Contains(string(ok.Body), "password") {
		t.Error("the login response must never contain password data")
	}

	if r := e.login("BUDI", testPassword); r.Code != 200 {
		t.Error("usernames must be case-insensitive")
	}

	wrongPw, unknown, inactive := e.login("budi", "nope-nope-nope"), e.login("nobody", testPassword), e.login("gone", testPassword)
	for name, r := range map[string]resp{"wrong password": wrongPw, "unknown user": unknown, "inactive account": inactive} {
		if r.Code != 401 {
			t.Errorf("%s: want 401, got %d", name, r.Code)
		}
	}
	if string(wrongPw.Body) != string(unknown.Body) || string(wrongPw.Body) != string(inactive.Body) {
		t.Error("every login failure must return the same message (no account enumeration)")
	}

	// Audit: successes and failures are both recorded, failures with success=false.
	if e.auditCount(`action='login' AND new_values->>'success'='true'`) < 2 {
		t.Error("successful logins must be audited")
	}
	if e.auditCount(`action='login' AND new_values->>'success'='false'`) != 3 {
		t.Error("failed logins must be audited")
	}
	if e.auditCount(`new_values::text ILIKE '%nope-nope%' OR new_values::text ILIKE '%password-123%'`) != 0 {
		t.Error("audit rows must never contain a password")
	}
}

// A-03: no token, a bad token, and a deactivated user's token are all refused.
func TestAuthenticationRequired(t *testing.T) {
	e := newEnv(t)
	id := e.seedUser("ani", auth.RoleWeighingAdmin, true)
	tok := e.token("ani")

	if r := e.do("GET", "/api/auth/me", "", nil); r.Code != 401 {
		t.Errorf("no token: want 401, got %d", r.Code)
	}
	if r := e.do("GET", "/api/auth/me", "garbage", nil); r.Code != 401 {
		t.Errorf("bad token: want 401, got %d", r.Code)
	}
	if r := e.do("GET", "/api/auth/me", tok, nil); r.Code != 200 || r.JSON(t)["username"] != "ani" {
		t.Errorf("valid token: %d %s", r.Code, r.Body)
	}

	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET is_active = false WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if r := e.do("GET", "/api/auth/me", tok, nil); r.Code != 401 {
		t.Errorf("a deactivated account's token must stop working immediately, got %d", r.Code)
	}
}

// A-06 (for the users module): only the Plant Manager may manage users.
func TestUsersRoutesAreManagerOnly(t *testing.T) {
	e := newEnv(t)
	tokens := map[string]string{}
	for _, role := range auth.AllRoles {
		e.seedUser("u_"+role, role, true)
		tokens[role] = e.token("u_" + role)
	}
	for _, role := range auth.AllRoles {
		want := 403
		if role == auth.RolePlantManager {
			want = 200
		}
		if r := e.do("GET", "/api/users/", tokens[role], nil); r.Code != want {
			t.Errorf("GET /users as %s: want %d, got %d", role, want, r.Code)
		}
		if role != auth.RolePlantManager {
			for _, call := range []struct{ m, p string }{
				{"POST", "/api/users/"}, {"PATCH", "/api/users/1"}, {"POST", "/api/users/1/reset-password"},
			} {
				if r := e.do(call.m, call.p, tokens[role], map[string]any{}); r.Code != 403 {
					t.Errorf("%s %s as %s: want 403, got %d", call.m, call.p, role, r.Code)
				}
			}
		}
	}
	if r := e.do("GET", "/api/users/", "", nil); r.Code != 401 {
		t.Errorf("unauthenticated: want 401, got %d", r.Code)
	}
}

func TestCreateUser(t *testing.T) {
	e := newEnv(t)
	e.seedUser("boss", auth.RolePlantManager, true)
	tok := e.token("boss")
	valid := map[string]string{"username": "Siti.W", "full_name": "Siti Wulandari", "role": auth.RoleWeighingAdmin, "password": "rahasia-123"}

	r := e.do("POST", "/api/users/", tok, valid)
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	if r.JSON(t)["username"] != "siti.w" {
		t.Error("username must be stored lowercase")
	}
	if e.login("siti.w", "rahasia-123").Code != 200 {
		t.Error("the new user must be able to log in")
	}

	if r := e.do("POST", "/api/users/", tok, map[string]string{"username": "SITI.W", "full_name": "Dup", "role": auth.RoleViewer, "password": "rahasia-123"}); r.Code != 409 || r.JSON(t)["field"] != "username" {
		t.Errorf("duplicate username (case-insensitive): want 409 on username, got %d %s", r.Code, r.Body)
	}

	bad := map[string]map[string]string{
		"username":  {"username": "a b", "full_name": "X", "role": auth.RoleViewer, "password": "rahasia-123"},
		"role":      {"username": "okuser", "full_name": "X", "role": "root", "password": "rahasia-123"},
		"password":  {"username": "okuser", "full_name": "X", "role": auth.RoleViewer, "password": "short"},
		"full_name": {"username": "okuser", "full_name": "  ", "role": auth.RoleViewer, "password": "rahasia-123"},
	}
	for field, body := range bad {
		if r := e.do("POST", "/api/users/", tok, body); r.Code != 422 || r.JSON(t)["field"] != field {
			t.Errorf("invalid %s: want 422 on that field, got %d %s", field, r.Code, r.Body)
		}
	}

	if e.auditCount(`action='create' AND entity='user' AND entity_id='siti.w'`) != 1 {
		t.Error("user creation must be audited once")
	}
	if e.auditCount(`new_values::text LIKE '%$2a$%' OR new_values::text ILIKE '%rahasia%'`) != 0 {
		t.Error("audit rows must not contain passwords or hashes")
	}
}

func TestUpdateUser(t *testing.T) {
	e := newEnv(t)
	managerID := e.seedUser("boss", auth.RolePlantManager, true)
	otherID := e.seedUser("worker", auth.RoleWeighingAdmin, true)
	tok := e.token("boss")
	path := func(id int64) string { return "/api/users/" + itoa(id) }

	r := e.do("PATCH", path(otherID), tok, map[string]any{"role": auth.RolePlantHead, "is_active": false})
	if r.Code != 200 || r.JSON(t)["role"] != auth.RolePlantHead || r.JSON(t)["is_active"] != false {
		t.Fatalf("update: %d %s", r.Code, r.Body)
	}
	if e.login("worker", testPassword).Code != 401 {
		t.Error("a deactivated user must not be able to log in")
	}
	if e.auditCount(`action='update' AND entity_id='worker' AND old_values->>'role'=$1 AND new_values->>'role'=$2`, auth.RoleWeighingAdmin, auth.RolePlantHead) != 1 {
		t.Error("the audit row must hold old and new values of the changed fields")
	}

	if r := e.do("PATCH", path(managerID), tok, map[string]any{"is_active": false}); r.Code != 409 {
		t.Errorf("deactivating yourself: want 409, got %d", r.Code)
	}
	if r := e.do("PATCH", path(managerID), tok, map[string]any{"role": auth.RoleViewer}); r.Code != 409 {
		t.Errorf("changing your own role: want 409, got %d", r.Code)
	}
	if r := e.do("PATCH", path(999999), tok, map[string]any{"full_name": "X"}); r.Code != 404 {
		t.Errorf("unknown id: want 404, got %d", r.Code)
	}
	if r := e.do("PATCH", path(otherID), tok, map[string]any{}); r.Code != 400 {
		t.Errorf("empty update: want 400, got %d", r.Code)
	}
	if r := e.do("PATCH", path(otherID), tok, map[string]any{"role": "root"}); r.Code != 422 {
		t.Errorf("invalid role: want 422, got %d", r.Code)
	}
}

func TestResetAndChangePassword(t *testing.T) {
	e := newEnv(t)
	e.seedUser("boss", auth.RolePlantManager, true)
	workerID := e.seedUser("worker", auth.RoleViewer, true)
	boss := e.token("boss")

	if r := e.do("POST", "/api/users/"+itoa(workerID)+"/reset-password", boss, map[string]string{"new_password": "short"}); r.Code != 422 {
		t.Errorf("short reset password: want 422, got %d", r.Code)
	}
	if r := e.do("POST", "/api/users/"+itoa(workerID)+"/reset-password", boss, map[string]string{"new_password": "brand-new-pw-1"}); r.Code != 200 {
		t.Fatalf("reset: %d %s", r.Code, r.Body)
	}
	if e.login("worker", testPassword).Code != 401 || e.login("worker", "brand-new-pw-1").Code != 200 {
		t.Error("after a reset only the new password must work")
	}

	worker := e.do("POST", "/api/auth/login", "", map[string]string{"username": "worker", "password": "brand-new-pw-1"}).JSON(t)["token"].(string)
	if r := e.do("POST", "/api/auth/change-password", worker, map[string]string{"current_password": "wrong-wrong", "new_password": "another-pw-123"}); r.Code != 422 || r.JSON(t)["field"] != "current_password" {
		t.Errorf("wrong current password: want 422, got %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/auth/change-password", worker, map[string]string{"current_password": "brand-new-pw-1", "new_password": "short"}); r.Code != 422 {
		t.Errorf("short new password: want 422, got %d", r.Code)
	}
	if r := e.do("POST", "/api/auth/change-password", worker, map[string]string{"current_password": "brand-new-pw-1", "new_password": "another-pw-123"}); r.Code != 200 {
		t.Fatalf("change: %d %s", r.Code, r.Body)
	}
	if e.login("worker", "brand-new-pw-1").Code != 401 || e.login("worker", "another-pw-123").Code != 200 {
		t.Error("after a change only the newest password must work")
	}
	if e.auditCount(`new_values::text ILIKE '%another-pw%' OR new_values::text ILIKE '%brand-new%' OR new_values::text LIKE '%$2a$%'`) != 0 {
		t.Error("password audit rows must not hold the password or its hash")
	}
}

func TestBootstrapAdmin(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	if created, err := handlers.BootstrapAdmin(ctx, e.pool, "", ""); err != nil || created {
		t.Fatalf("empty env must do nothing: %v %v", created, err)
	}
	if created, err := handlers.BootstrapAdmin(ctx, e.pool, "admin", "first-password-1"); err != nil || !created {
		t.Fatalf("first start must create the admin: %v %v", created, err)
	}
	if r := e.login("admin", "first-password-1"); r.Code != 200 || r.JSON(t)["user"].(map[string]any)["role"] != auth.RolePlantManager {
		t.Fatalf("the bootstrap account must be a Plant Manager: %d %s", r.Code, r.Body)
	}
	if created, _ := handlers.BootstrapAdmin(ctx, e.pool, "other", "second-password-1"); created {
		t.Error("bootstrap must not create anything once a user exists")
	}
	if _, err := handlers.BootstrapAdmin(ctx, e.pool, "weak", "short"); err == nil {
		// Users exist already so this is a no-op; the password rule is covered by auth tests.
		t.Log("bootstrap is a no-op when users exist")
	}
}

// L-02: running the migrations again on a migrated database changes nothing and does not fail.
func TestMigrationsAreIdempotent(t *testing.T) {
	e := newEnv(t)
	if err := db.Migrate(context.Background(), e.pool, migrations.FS, "."); err != nil {
		t.Fatalf("second migration run failed: %v", err)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM schema_migrations`).Scan(&n); err != nil || n < 2 {
		t.Fatalf("expected the migrations recorded once, got %d (%v)", n, err)
	}
}

func itoa(n int64) string {
	return strings.TrimSpace(strings.Replace(string(mustJSON(n)), "\"", "", -1))
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

func (e *env) ctx() context.Context { return context.Background() }
