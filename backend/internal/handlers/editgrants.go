package handlers

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"timbangan/internal/editrules"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
)

// GrantHours is how long an approved edit request stays usable. The client has not said (open
// question Q3); the grant is also single-use: one edit or one delete, whichever comes first.
const GrantHours = 24

// checkEdit applies the edit rules for a change to one transaction. Inside the role's own window it
// returns grant 0. Outside it, an approved, unexpired request of this user for this transaction and
// action is accepted and its id returned, so the caller marks it used in the same database
// transaction (consumeGrant). With neither, it returns a *denied that becomes a 403 (with
// needs_request set when a request is possible).
func checkEdit(ctx context.Context, tx pgx.Tx, actor *middleware.User, kind string, txID int64, action string, txDate, now time.Time) (int64, error) {
	d := editrules.Check(actor.Role, txDate, now)
	switch d {
	case editrules.Allowed:
		return 0, nil
	case editrules.Forbidden:
		return 0, &denied{d}
	}
	var id int64
	err := tx.QueryRow(ctx, `SELECT id FROM edit_requests
		WHERE kind = $1 AND tx_id = $2 AND action = $3 AND requester_id = $4 AND status = 'disetujui' AND expires_at > $5
		ORDER BY id LIMIT 1 FOR UPDATE`, kind, txID, action, actor.ID, now).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, &denied{d}
	}
	return id, err
}

// consumeGrant marks a grant used and writes its own audit row; it returns the text to put in the
// reason of the edit's audit row, which links the two.
func consumeGrant(ctx context.Context, tx pgx.Tx, id int64, actor *middleware.User, now time.Time) (string, error) {
	if _, err := tx.Exec(ctx, "UPDATE edit_requests SET status = 'selesai', used_at = $2 WHERE id = $1", id, now); err != nil {
		return "", err
	}
	err := store.InsertAudit(ctx, tx, store.AuditEntry{
		UserID: &actor.ID, Action: "update", Entity: "edit_requests", EntityID: fmt.Sprint(id),
		Old: map[string]any{"status": "disetujui"}, New: map[string]any{"status": "selesai", "used_at": now},
		Reason: "izin edit dipakai",
	})
	return fmt.Sprintf("izin edit #%d", id), err
}
