package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/editrules"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
)

// EditRequestsHandler implements the approval flow of docs/02-roles-permissions.md:
//
//	Anggota (weighing_admin) -> SPV (plant_head) -> Pengawas (plant_manager)
//	SPV                      -> Pengawas
//
// A final approval opens a one-time grant for that user, transaction and action (edit or delete),
// valid for GrantHours. The edit/delete handlers consume it (editgrants.go). Every step is audited.
type EditRequestsHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type EditRequestDTO struct {
	ID            int64      `json:"id"`
	Kind          string     `json:"kind"`
	TxID          int64      `json:"tx_id"`
	TxDate        string     `json:"tx_date"`
	TxSummary     string     `json:"tx_summary"`
	Action        string     `json:"action"`
	Reason        string     `json:"reason"`
	Status        string     `json:"status"`
	Requester     string     `json:"requester"`
	RequesterID   int64      `json:"requester_id"`
	RequesterRole string     `json:"requester_role"`
	SPVBy         *string    `json:"spv_by"`
	SPVAt         *time.Time `json:"spv_at"`
	SPVNote       string     `json:"spv_note"`
	PengawasBy    *string    `json:"pengawas_by"`
	PengawasAt    *time.Time `json:"pengawas_at"`
	PengawasNote  string     `json:"pengawas_note"`
	ExpiresAt     *time.Time `json:"expires_at"`
	UsedAt        *time.Time `json:"used_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

const requestSelect = `
SELECT e.id, e.kind, e.tx_id, to_char(e.tx_date, 'YYYY-MM-DD'),
       COALESCE(CASE WHEN r.id IS NOT NULL THEN rc.name || ' - ' || r.plate_no || ' - ' || r.net_kg || ' kg'
                     WHEN o.id IS NOT NULL THEN oc.name || ' - ' || o.plate_no || ' - ' || o.net_kg || ' kg' END, '(data sudah dihapus)'),
       e.action, e.reason, e.status, u.full_name, e.requester_id, e.requester_role,
       sb.full_name, e.spv_at, e.spv_note, pb.full_name, e.pengawas_at, e.pengawas_note, e.expires_at, e.used_at, e.created_at
FROM edit_requests e
JOIN users u ON u.id = e.requester_id
LEFT JOIN users sb ON sb.id = e.spv_by
LEFT JOIN users pb ON pb.id = e.pengawas_by
LEFT JOIN receipts r ON e.kind = 'receipt' AND r.id = e.tx_id
LEFT JOIN receipt_categories rc ON rc.id = r.category_id
LEFT JOIN outputs o ON e.kind = 'output' AND o.id = e.tx_id
LEFT JOIN output_categories oc ON oc.id = o.category_id`

func scanRequest(row pgx.Row) (EditRequestDTO, error) {
	var d EditRequestDTO
	err := row.Scan(&d.ID, &d.Kind, &d.TxID, &d.TxDate, &d.TxSummary, &d.Action, &d.Reason, &d.Status, &d.Requester, &d.RequesterID, &d.RequesterRole,
		&d.SPVBy, &d.SPVAt, &d.SPVNote, &d.PengawasBy, &d.PengawasAt, &d.PengawasNote, &d.ExpiresAt, &d.UsedAt, &d.CreatedAt)
	return d, err
}

func getRequest(ctx context.Context, q querier, id int64) (EditRequestDTO, error) {
	return scanRequest(q.QueryRow(ctx, requestSelect+" WHERE e.id = $1", id))
}

// expireStale moves approved requests whose window has passed to "kedaluwarsa". It runs before every
// read or decision, so no background job is needed, and each expiry is audited.
func (h *EditRequestsHandler) expireStale(ctx context.Context) error {
	now := clock(h.Now)
	return store.WithAudit(ctx, h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		rows, err := tx.Query(ctx, "UPDATE edit_requests SET status = 'kedaluwarsa' WHERE status = 'disetujui' AND expires_at <= $1 RETURNING id", now)
		if err != nil {
			return store.AuditEntry{}, err
		}
		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return store.AuditEntry{}, err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if len(ids) == 0 {
			return store.AuditEntry{}, errNothingToDo
		}
		for _, id := range ids[1:] {
			if err := store.InsertAudit(ctx, tx, expiryAudit(id)); err != nil {
				return store.AuditEntry{}, err
			}
		}
		return expiryAudit(ids[0]), nil
	})
}

var errNothingToDo = errors.New("nothing to do")

func expiryAudit(id int64) store.AuditEntry {
	return store.AuditEntry{Action: "update", Entity: "edit_requests", EntityID: strconv.FormatInt(id, 10),
		Old: map[string]any{"status": "disetujui"}, New: map[string]any{"status": "kedaluwarsa"}, Reason: "jendela edit habis"}
}

func (h *EditRequestsHandler) expire(w http.ResponseWriter, r *http.Request) bool {
	if err := h.expireStale(r.Context()); err != nil && !errors.Is(err, errNothingToDo) {
		httpx.Error(w, http.StatusInternalServerError, "could not update edit requests")
		return false
	}
	return true
}

type requestInput struct {
	Kind   string `json:"kind"`
	TxID   int64  `json:"tx_id"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}

// Create files a request. Only Anggota and SPV may (the route enforces it), and only when they could
// not make the change themselves right now.
func (h *EditRequestsHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	var in requestInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	switch {
	case in.Kind != "receipt" && in.Kind != "output":
		httpx.FieldError(w, http.StatusUnprocessableEntity, "kind", "kind harus receipt atau output")
		return
	case in.Action != "edit" && in.Action != "delete":
		httpx.FieldError(w, http.StatusUnprocessableEntity, "action", "aksi harus edit atau delete")
		return
	case in.Reason == "":
		httpx.FieldError(w, http.StatusUnprocessableEntity, "reason", "alasan wajib diisi")
		return
	case len([]rune(in.Reason)) > 255:
		httpx.FieldError(w, http.StatusUnprocessableEntity, "reason", "alasan maksimal 255 karakter")
		return
	}
	if !h.expire(w, r) {
		return
	}
	table := map[string]string{"receipt": "receipts", "output": "outputs"}[in.Kind]
	var created EditRequestDTO
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var txDate time.Time
		if err := tx.QueryRow(r.Context(), "SELECT tx_date FROM "+table+" WHERE id = $1", in.TxID).Scan(&txDate); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return store.AuditEntry{}, &clientError{http.StatusNotFound, "data tidak ditemukan"}
			}
			return store.AuditEntry{}, err
		}
		day := time.Date(txDate.Year(), txDate.Month(), txDate.Day(), 0, 0, 0, 0, timeutil.Location)
		switch editrules.Check(actor.Role, day, clock(h.Now)) {
		case editrules.NeedsRequest:
		case editrules.BeyondLimit:
			return store.AuditEntry{}, errUnprocessable("data ini sudah lewat H+5; permohonan hanya dapat diajukan oleh SPV atau Pengawas yang mengubah langsung")
		default:
			return store.AuditEntry{}, errUnprocessable("Anda dapat mengubah data ini langsung; permohonan tidak diperlukan")
		}
		status := "menunggu_spv"
		if actor.Role == auth.RolePlantHead {
			status = "menunggu_pengawas"
		}
		var id int64
		err := tx.QueryRow(r.Context(), `INSERT INTO edit_requests (kind, tx_id, tx_date, action, reason, status, requester_id, requester_role)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id`, in.Kind, in.TxID, txDate, in.Action, in.Reason, status, actor.ID, actor.Role).Scan(&id)
		if err != nil {
			if strings.Contains(err.Error(), "edit_requests_one_open_idx") {
				return store.AuditEntry{}, errConflict("sudah ada permohonan yang masih berjalan untuk data dan aksi ini")
			}
			return store.AuditEntry{}, err
		}
		if created, err = getRequest(r.Context(), tx, id); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "edit_requests", EntityID: strconv.FormatInt(id, 10), Reason: in.Reason,
			New: map[string]any{"kind": in.Kind, "tx_id": in.TxID, "action": in.Action, "status": status}}, nil
	})
	if err != nil {
		failTx(w, err, "could not file the request")
		return
	}
	httpx.JSON(w, http.StatusCreated, created)
}

// List: scope=inbox (requests waiting for this user's decision), mine (own requests), history
// (closed requests of everybody; Plant Manager and Kepala Pelaksana).
func (h *EditRequestsHandler) List(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	if !h.expire(w, r) {
		return
	}
	var where string
	var args []any
	switch scope := r.URL.Query().Get("scope"); scope {
	case "inbox":
		switch actor.Role {
		case auth.RolePlantHead:
			where = " WHERE e.status = 'menunggu_spv'"
		case auth.RolePlantManager:
			where = " WHERE e.status = 'menunggu_pengawas'"
		default:
			httpx.Error(w, http.StatusForbidden, "peran Anda tidak memutuskan permohonan")
			return
		}
	case "mine":
		where, args = " WHERE e.requester_id = $1", []any{actor.ID}
	case "history":
		if actor.Role != auth.RolePlantManager && actor.Role != auth.RolePlantHead {
			httpx.Error(w, http.StatusForbidden, "peran Anda tidak dapat melihat riwayat semua permohonan")
			return
		}
		where = " WHERE e.status IN ('ditolak', 'selesai', 'kedaluwarsa')"
	default:
		httpx.FieldError(w, http.StatusUnprocessableEntity, "scope", "scope harus inbox, mine, atau history")
		return
	}
	rows, err := h.Pool.Query(r.Context(), requestSelect+where+" ORDER BY e.id DESC LIMIT 200", args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load requests")
		return
	}
	defer rows.Close()
	items := []EditRequestDTO{}
	for rows.Next() {
		d, err := scanRequest(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load requests")
			return
		}
		items = append(items, d)
	}
	httpx.JSON(w, http.StatusOK, items)
}

// Count feeds the badge on the menu: requests waiting for this user's decision plus own approved
// requests that are ready to be used.
func (h *EditRequestsHandler) Count(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	if !h.expire(w, r) {
		return
	}
	inbox := map[string]string{auth.RolePlantHead: "menunggu_spv", auth.RolePlantManager: "menunggu_pengawas"}[actor.Role]
	var pending, ready int
	if err := h.Pool.QueryRow(r.Context(), `SELECT
		(SELECT count(*) FROM edit_requests WHERE status = $1),
		(SELECT count(*) FROM edit_requests WHERE status = 'disetujui' AND requester_id = $2)`, inbox, actor.ID).Scan(&pending, &ready); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not count requests")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"pending_decisions": pending, "ready_to_use": ready, "badge": pending + ready})
}

type decisionInput struct {
	Decision string `json:"decision"` // approve | reject
	Note     string `json:"note"`
}

// Decide records the decision of the stage that matches the caller's role: SPV decides requests of
// Anggota, Pengawas decides requests waiting for Pengawas. Nobody decides their own request.
func (h *EditRequestsHandler) Decide(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	var in decisionInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Decision != "approve" && in.Decision != "reject" {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "decision", "keputusan harus approve atau reject")
		return
	}
	if in.Decision == "reject" && in.Note == "" {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "note", "alasan penolakan wajib diisi")
		return
	}
	if len([]rune(in.Note)) > 255 {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "note", "catatan maksimal 255 karakter")
		return
	}
	if !h.expire(w, r) {
		return
	}
	now := clock(h.Now)
	var out EditRequestDTO
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var status string
		var requester int64
		if err := tx.QueryRow(r.Context(), "SELECT status, requester_id FROM edit_requests WHERE id = $1 FOR UPDATE", id).Scan(&status, &requester); err != nil {
			return store.AuditEntry{}, err
		}
		if requester == actor.ID {
			return store.AuditEntry{}, &clientError{http.StatusForbidden, "Anda tidak dapat memutuskan permohonan Anda sendiri"}
		}
		stage := map[string]string{"menunggu_spv": auth.RolePlantHead, "menunggu_pengawas": auth.RolePlantManager}[status]
		if stage == "" {
			return store.AuditEntry{}, errConflict("permohonan ini sudah tidak menunggu keputusan")
		}
		if actor.Role != stage {
			return store.AuditEntry{}, &clientError{http.StatusForbidden, "keputusan tahap ini bukan wewenang peran Anda"}
		}
		newStatus := "ditolak"
		if in.Decision == "approve" {
			newStatus = map[string]string{"menunggu_spv": "menunggu_pengawas", "menunggu_pengawas": "disetujui"}[status]
		}
		var err error
		switch {
		case status == "menunggu_spv":
			_, err = tx.Exec(r.Context(), "UPDATE edit_requests SET status = $2, spv_by = $3, spv_at = $4, spv_note = $5 WHERE id = $1", id, newStatus, actor.ID, now, in.Note)
		case newStatus == "disetujui":
			_, err = tx.Exec(r.Context(), `UPDATE edit_requests SET status = $2, pengawas_by = $3, pengawas_at = $4, pengawas_note = $5,
				approved_at = $4, expires_at = $6 WHERE id = $1`, id, newStatus, actor.ID, now, in.Note, now.Add(GrantHours*time.Hour))
		default:
			_, err = tx.Exec(r.Context(), "UPDATE edit_requests SET status = $2, pengawas_by = $3, pengawas_at = $4, pengawas_note = $5 WHERE id = $1", id, newStatus, actor.ID, now, in.Note)
		}
		if err != nil {
			return store.AuditEntry{}, err
		}
		if out, err = getRequest(r.Context(), tx, id); err != nil {
			return store.AuditEntry{}, err
		}
		stageName := map[string]string{"menunggu_spv": "spv", "menunggu_pengawas": "pengawas"}[status]
		return store.AuditEntry{UserID: &actor.ID, Action: in.Decision, Entity: "edit_requests", EntityID: strconv.FormatInt(id, 10), Reason: in.Note,
			Old: map[string]any{"status": status}, New: map[string]any{"status": newStatus, "stage": stageName}}, nil
	})
	if err != nil {
		failTx(w, err, "could not record the decision")
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
