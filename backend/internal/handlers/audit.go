package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/weighing"
)

// AuditHandler shows the append-only audit log to Plant Manager and Kepala Pelaksana (docs/07).
// There is deliberately no write endpoint: rows are only ever created by the code paths that make
// the change they describe.
type AuditHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type AuditDTO struct {
	ID         int64           `json:"id"`
	OccurredAt time.Time       `json:"occurred_at"`
	UserID     *int64          `json:"user_id"`
	Username   *string         `json:"username"` // nil for system events (no user)
	FullName   *string         `json:"full_name"`
	Action     string          `json:"action"`
	Entity     string          `json:"entity"`
	EntityID   *string         `json:"entity_id"`
	Old        json.RawMessage `json:"old_values"`
	New        json.RawMessage `json:"new_values"`
	Reason     *string         `json:"reason"`
}

const auditSelect = `
SELECT a.id, a.occurred_at, a.user_id, u.username, u.full_name, a.action, a.entity, a.entity_id,
       a.old_values, a.new_values, a.reason
FROM audit_logs a LEFT JOIN users u ON u.id = a.user_id`

var auditActions = map[string]bool{"create": true, "update": true, "delete": true, "approve": true, "reject": true, "login": true, "export": true}

// auditFilter reads date_from/date_to (calendar dates in the plant's zone), user_id, action,
// entity and q (searches the record id).
func auditFilter(r *http.Request) (filter, error) {
	var f filter
	if v, ok, err := dateParam(r, "date_from"); err != nil {
		return f, err
	} else if ok {
		f.add("(a.occurred_at AT TIME ZONE 'Asia/Jakarta')::date >= ?::date", v)
	}
	if v, ok, err := dateParam(r, "date_to"); err != nil {
		return f, err
	} else if ok {
		f.add("(a.occurred_at AT TIME ZONE 'Asia/Jakarta')::date <= ?::date", v)
	}
	if v, ok, err := intParam(r, "user_id"); err != nil {
		return f, err
	} else if ok {
		f.add("a.user_id = ?", v)
	}
	if v := r.URL.Query().Get("action"); v != "" {
		if !auditActions[v] {
			return f, &weighing.Problem{Field: "action", Message: "aksi tidak dikenal"}
		}
		f.add("a.action = ?", v)
	}
	if v := r.URL.Query().Get("entity"); v != "" {
		f.add("a.entity = ?", v)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		f.add("a.entity_id ILIKE ? ESCAPE '\\'", "%"+escapeLike(q)+"%")
	}
	return f, nil
}

func (h *AuditHandler) List(w http.ResponseWriter, r *http.Request) {
	f, err := auditFilter(r)
	if err != nil {
		writeProblem(w, err)
		return
	}
	pg := pageParams(r)
	var total int
	if err := h.Pool.QueryRow(r.Context(), "SELECT count(*) FROM audit_logs a"+f.where(), f.args...).Scan(&total); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the audit log")
		return
	}
	args := append(append([]any{}, f.args...), pg.Size, pg.offset())
	rows, err := h.Pool.Query(r.Context(), auditSelect+f.where()+
		" ORDER BY a.occurred_at DESC, a.id DESC LIMIT $"+strconv.Itoa(len(f.args)+1)+" OFFSET $"+strconv.Itoa(len(f.args)+2), args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the audit log")
		return
	}
	defer rows.Close()
	items := []AuditDTO{}
	for rows.Next() {
		var d AuditDTO
		if err := rows.Scan(&d.ID, &d.OccurredAt, &d.UserID, &d.Username, &d.FullName, &d.Action, &d.Entity, &d.EntityID, &d.Old, &d.New, &d.Reason); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the audit log")
			return
		}
		items = append(items, d)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": pg.Number, "page_size": pg.Size})
}

// Options feeds the filter dropdowns: the users and entities that actually appear in the log.
func (h *AuditHandler) Options(w http.ResponseWriter, r *http.Request) {
	type userOpt struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		FullName string `json:"full_name"`
	}
	users := []userOpt{}
	rows, err := h.Pool.Query(r.Context(),
		`SELECT id, username, full_name FROM users WHERE id IN (SELECT DISTINCT user_id FROM audit_logs WHERE user_id IS NOT NULL) ORDER BY username`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the filter options")
		return
	}
	for rows.Next() {
		var u userOpt
		if err := rows.Scan(&u.ID, &u.Username, &u.FullName); err != nil {
			rows.Close()
			httpx.Error(w, http.StatusInternalServerError, "could not load the filter options")
			return
		}
		users = append(users, u)
	}
	rows.Close()
	entities := []string{}
	rows, err = h.Pool.Query(r.Context(), `SELECT DISTINCT entity FROM audit_logs ORDER BY entity`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the filter options")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the filter options")
			return
		}
		entities = append(entities, e)
	}
	actions := []string{"create", "update", "delete", "approve", "reject", "login", "export"}
	httpx.JSON(w, http.StatusOK, map[string]any{"users": users, "entities": entities, "actions": actions})
}

// Export streams the filtered log as Excel. The export itself is written to the log first.
func (h *AuditHandler) Export(w http.ResponseWriter, r *http.Request) {
	f, err := auditFilter(r)
	if err != nil {
		writeProblem(w, err)
		return
	}
	var count int
	if err := h.Pool.QueryRow(r.Context(), "SELECT count(*) FROM audit_logs a"+f.where(), f.args...).Scan(&count); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	if !auditExport(r.Context(), w, h.Pool, r, "audit_logs", count) {
		return
	}
	rows, err := h.Pool.Query(r.Context(), auditSelect+f.where()+" ORDER BY a.occurred_at DESC, a.id DESC", f.args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	defer rows.Close()
	s, err := newSheet("Audit Log", []string{"Waktu", "Pengguna", "Nama", "Aksi", "Entitas", "ID", "Nilai lama", "Nilai baru", "Alasan"},
		[]float64{20, 16, 24, 10, 16, 14, 40, 40, 30})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	defer s.close()
	for rows.Next() {
		var d AuditDTO
		if err := rows.Scan(&d.ID, &d.OccurredAt, &d.UserID, &d.Username, &d.FullName, &d.Action, &d.Entity, &d.EntityID, &d.Old, &d.New, &d.Reason); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not export")
			return
		}
		if err := s.add(xDateTime(d.OccurredAt), deref(d.Username, "(sistem)"), deref(d.FullName, ""), d.Action, d.Entity,
			deref(d.EntityID, ""), string(d.Old), string(d.New), deref(d.Reason, "")); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not export")
			return
		}
	}
	if rows.Err() != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	_ = s.send(w, "audit-log-"+exportStamp(r, h.Now)+".xlsx")
}

func deref(s *string, fallback string) string {
	if s == nil {
		return fallback
	}
	return *s
}

// auditExport records one `export` row (who, what, the filters, how many rows) and returns false
// after answering 500 if it could not be written: an export without a trace must not happen.
func auditExport(ctx context.Context, w http.ResponseWriter, pool *pgxpool.Pool, r *http.Request, what string, rows int) bool {
	actor := middleware.CurrentUser(ctx)
	filters := map[string]string{}
	for k, v := range r.URL.Query() {
		if len(v) > 0 && v[0] != "" {
			filters[k] = v[0]
		}
	}
	err := store.InsertAudit(ctx, pool, store.AuditEntry{
		UserID: &actor.ID, Action: "export", Entity: what,
		New: map[string]any{"filters": filters, "rows": rows, "path": r.URL.Path},
	})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not record the export")
		return false
	}
	return true
}
