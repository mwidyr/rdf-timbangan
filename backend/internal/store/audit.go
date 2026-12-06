// Package store holds database helpers shared by every module.
package store

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AuditEntry is one row of audit_logs. Old/New are marshalled to JSON; pass nil when not applicable.
// Never put password hashes or tokens in Old/New.
type AuditEntry struct {
	UserID   *int64
	Action   string // create | update | delete | approve | reject | login | export
	Entity   string
	EntityID string
	Old      any
	New      any
	Reason   string
}

// WithAudit runs fn inside a database transaction and writes the audit entry fn returns in the
// SAME transaction. If fn or the audit insert fails, nothing is committed: a data change can never
// exist without its audit row, and an audit row never exists for a change that was rolled back.
// Every write in the application goes through this function (or InsertAudit for events that have
// no data change, such as a failed login).
func WithAudit(ctx context.Context, pool *pgxpool.Pool, fn func(tx pgx.Tx) (AuditEntry, error)) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // harmless after a successful commit

	entry, err := fn(tx)
	if err != nil {
		return err
	}
	if err := InsertAudit(ctx, tx, entry); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Execer is satisfied by both *pgxpool.Pool and pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// InsertAudit writes one audit row using the given pool or transaction.
func InsertAudit(ctx context.Context, q Execer, e AuditEntry) error {
	oldJSON, err := marshal(e.Old)
	if err != nil {
		return err
	}
	newJSON, err := marshal(e.New)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx,
		`INSERT INTO audit_logs (user_id, action, entity, entity_id, old_values, new_values, reason)
		 VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, NULLIF($7, ''))`,
		e.UserID, e.Action, e.Entity, e.EntityID, oldJSON, newJSON, e.Reason)
	return err
}

func marshal(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	return json.Marshal(v)
}
