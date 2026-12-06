package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/editrules"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/timeutil"
)

// HistoryHandler lists the audit trail of ONE transaction. It reads the same append-only
// audit_logs as the Audit Log page, but is open to Anggota too, limited to rows still within H+5
// (client feedback 25 Nov 2026; the H+5 limit for Anggota is a recommendation, not a client rule).
type HistoryHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

// History serves GET /{receipts|outputs}/{id}/history. entity is the audit_logs entity name, which
// is also the table name.
func (h *HistoryHandler) History(entity string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(chiParam(r, "id"), 10, 64)
		if err != nil {
			httpx.Error(w, http.StatusNotFound, "data tidak ditemukan")
			return
		}
		actor := middleware.CurrentUser(r.Context())
		idText := strconv.FormatInt(id, 10)

		// The row may have been deleted, and an update entry only holds the changed fields, so the date
		// comes from the table when the row exists and otherwise from the newest entry that has one.
		var txDate *time.Time
		err = h.Pool.QueryRow(r.Context(), "SELECT tx_date FROM "+entity+" WHERE id = $1", id).Scan(&txDate)
		if errors.Is(err, pgx.ErrNoRows) {
			err = h.Pool.QueryRow(r.Context(), `SELECT COALESCE(new_values->>'tx_date', old_values->>'tx_date')::date
				FROM audit_logs WHERE entity = $1 AND entity_id = $2 AND action IN ('create', 'update', 'delete')
				AND COALESCE(new_values->>'tx_date', old_values->>'tx_date') IS NOT NULL
				ORDER BY occurred_at DESC, id DESC LIMIT 1`, entity, idText).Scan(&txDate)
		}
		if err != nil || txDate == nil {
			httpx.Error(w, http.StatusNotFound, "riwayat tidak ditemukan")
			return
		}
		if actor.Role == auth.RoleWeighingAdmin {
			day := time.Date(txDate.Year(), txDate.Month(), txDate.Day(), 0, 0, 0, 0, timeutil.Location)
			if timeutil.DaysBetween(day, clock(h.Now)) > editrules.RequestWindowDays {
				httpx.Error(w, http.StatusForbidden, "riwayat hanya dapat dilihat untuk data sampai H+5")
				return
			}
		}

		rows, err := h.Pool.Query(r.Context(), auditSelect+
			` WHERE a.entity = $1 AND a.entity_id = $2 AND a.action IN ('create', 'update', 'delete')
			ORDER BY a.occurred_at DESC, a.id DESC`, entity, idText)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the history")
			return
		}
		defer rows.Close()
		items := []AuditDTO{}
		for rows.Next() {
			var d AuditDTO
			if err := rows.Scan(&d.ID, &d.OccurredAt, &d.UserID, &d.Username, &d.FullName, &d.Action, &d.Entity, &d.EntityID, &d.Old, &d.New, &d.Reason); err != nil {
				httpx.Error(w, http.StatusInternalServerError, "could not load the history")
				return
			}
			items = append(items, d)
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	}
}
