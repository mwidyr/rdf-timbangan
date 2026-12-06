package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"timbangan/internal/store"
	"timbangan/internal/testutil"
)

func count(t *testing.T, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, table string) int {
	t.Helper()
	var n int
	if err := q.QueryRow(context.Background(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

const insertUser = `INSERT INTO users (username, full_name, password_hash, role) VALUES ('u1', 'U One', 'x', 'viewer')`

// F-01: the change and its audit row are committed together.
func TestWithAuditCommitsChangeAndAuditTogether(t *testing.T) {
	pool := testutil.NewPool(t)
	err := store.WithAudit(context.Background(), pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		_, err := tx.Exec(context.Background(), insertUser)
		return store.AuditEntry{Action: "create", Entity: "user", EntityID: "u1", New: map[string]any{"username": "u1"}}, err
	})
	if err != nil {
		t.Fatal(err)
	}
	if count(t, pool, "users") != 1 || count(t, pool, "audit_logs") != 1 {
		t.Fatal("expected one user and one audit row")
	}
}

// F-02: if the change fails, there is no data change and no orphan audit row.
func TestWithAuditRollsBackWhenChangeFails(t *testing.T) {
	pool := testutil.NewPool(t)
	boom := errors.New("boom")
	err := store.WithAudit(context.Background(), pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		if _, err := tx.Exec(context.Background(), insertUser); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{}, boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("expected boom, got %v", err)
	}
	if count(t, pool, "users") != 0 || count(t, pool, "audit_logs") != 0 {
		t.Fatal("a failed change must leave neither data nor audit rows")
	}
}

// F-02: if the audit row cannot be written, the data change is rolled back too.
func TestWithAuditRollsBackWhenAuditFails(t *testing.T) {
	pool := testutil.NewPool(t)
	err := store.WithAudit(context.Background(), pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		_, err := tx.Exec(context.Background(), insertUser)
		return store.AuditEntry{Action: "not-a-valid-action", Entity: "user"}, err
	})
	if err == nil {
		t.Fatal("an invalid audit entry must fail the whole operation")
	}
	if count(t, pool, "users") != 0 {
		t.Fatal("the data change must be rolled back when its audit row is rejected")
	}
}

// F-03: audit_logs refuses UPDATE and DELETE even from a direct query.
func TestAuditLogsAreAppendOnly(t *testing.T) {
	pool := testutil.NewPool(t)
	ctx := context.Background()
	if err := store.InsertAudit(ctx, pool, store.AuditEntry{Action: "login", Entity: "user", EntityID: "u1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE audit_logs SET reason = 'tampered'`); err == nil {
		t.Error("UPDATE on audit_logs must be refused")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM audit_logs`); err == nil {
		t.Error("DELETE on audit_logs must be refused")
	}
	if count(t, pool, "audit_logs") != 1 {
		t.Error("the audit row must still be there")
	}
}
