package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
	"timbangan/internal/weighing"
)

// NotesHandler: operational notes shown beside the daily production chart. Everyone who sees the
// dashboard reads them; Pengawas and SPV write them (the router enforces this).
type NotesHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type NoteDTO struct {
	ID        int64     `json:"id"`
	NoteDate  string    `json:"note_date"`
	Plant     *string   `json:"plant"`
	Body      string    `json:"body"`
	Author    string    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

const maxNoteRunes = 255

// validPlant accepts "" (whole facility, stored as NULL), "msw" or "lfw".
func validPlant(p string) bool { return p == "" || p == "msw" || p == "lfw" }

// List returns the newest notes first. `limit` defaults to 10, at most 50.
func (h *NotesHandler) List(w http.ResponseWriter, r *http.Request) {
	limit := 10
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		limit = min(v, 50)
	}
	rows, err := h.Pool.Query(r.Context(), `SELECT n.id, to_char(n.note_date, 'YYYY-MM-DD'), n.plant, n.body, u.full_name, n.created_at
		FROM daily_notes n JOIN users u ON u.id = n.created_by
		ORDER BY n.note_date DESC, n.id DESC LIMIT $1`, limit)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the notes")
		return
	}
	defer rows.Close()
	items := []NoteDTO{}
	for rows.Next() {
		var n NoteDTO
		if err := rows.Scan(&n.ID, &n.NoteDate, &n.Plant, &n.Body, &n.Author, &n.CreatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the notes")
			return
		}
		items = append(items, n)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

type noteInput struct {
	NoteDate string `json:"note_date"`
	Plant    string `json:"plant"`
	Body     string `json:"body"`
}

func (h *NotesHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	var in noteInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Body = strings.TrimSpace(in.Body)
	if in.NoteDate == "" {
		in.NoteDate = timeutil.DateOf(clock(h.Now)).Format("2006-01-02")
	}
	switch {
	case !validDate(in.NoteDate):
		writeProblem(w, &weighing.Problem{Field: "note_date", Message: "tanggal harus berformat YYYY-MM-DD"})
		return
	case !validPlant(in.Plant):
		writeProblem(w, &weighing.Problem{Field: "plant", Message: "plant harus msw atau lfw"})
		return
	case in.Body == "":
		writeProblem(w, &weighing.Problem{Field: "body", Message: "catatan tidak boleh kosong"})
		return
	case len([]rune(in.Body)) > maxNoteRunes:
		writeProblem(w, &weighing.Problem{Field: "body", Message: "catatan maksimal 255 karakter"})
		return
	}
	var plant *string
	if in.Plant != "" {
		plant = &in.Plant
	}
	var out NoteDTO
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		if err := tx.QueryRow(r.Context(), `WITH n AS (
				INSERT INTO daily_notes (note_date, plant, body, created_by) VALUES ($1::date, $2, $3, $4) RETURNING *)
			SELECT n.id, to_char(n.note_date, 'YYYY-MM-DD'), n.plant, n.body, u.full_name, n.created_at FROM n JOIN users u ON u.id = n.created_by`,
			in.NoteDate, plant, in.Body, actor.ID).Scan(&out.ID, &out.NoteDate, &out.Plant, &out.Body, &out.Author, &out.CreatedAt); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "daily_notes", EntityID: strconv.FormatInt(out.ID, 10),
			New: map[string]any{"note_date": out.NoteDate, "plant": out.Plant, "body": out.Body}}, nil
	})
	if err != nil {
		failTx(w, err, "could not save the note")
		return
	}
	httpx.JSON(w, http.StatusCreated, out)
}

func (h *NotesHandler) Delete(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, err := strconv.ParseInt(chiParam(r, "id"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "catatan tidak ditemukan")
		return
	}
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var date, body string
		var plant *string
		if err := tx.QueryRow(r.Context(), `DELETE FROM daily_notes WHERE id = $1 RETURNING to_char(note_date, 'YYYY-MM-DD'), plant, body`, id).Scan(&date, &plant, &body); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "delete", Entity: "daily_notes", EntityID: strconv.FormatInt(id, 10),
			Old: map[string]any{"note_date": date, "plant": plant, "body": body}}, nil
	})
	if err != nil {
		failTx(w, err, "could not delete the note")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func validDate(s string) bool {
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}
