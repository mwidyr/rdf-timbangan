package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
	"timbangan/internal/weighing"
)

// StockHandler: stock per storage location and the opening balances it starts from.
//
// Stock = latest opening balance on or before the date + everything that landed in the location from
// that balance's date up to the date (receipts and outputs, "Move Material" outputs included).
// Nothing is subtracted: the template has no "from" location (docs/open-questions.md Q2).
type StockHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type StockRow struct {
	LocationID  int64   `json:"location_id"`
	Location    string  `json:"location"`
	OpeningKg   int64   `json:"opening_kg"`
	OpeningDate *string `json:"opening_date"` // nil: no opening balance entered, counting from the first transaction
	InKg        int64   `json:"in_kg"`
	InTrips     int64   `json:"in_trips"`
	MovedInKg   int64   `json:"moved_in_kg"` // the part of InKg that came from "Move Material" entries
	StockKg     int64   `json:"stock_kg"`
}

const stockSQL = `
SELECT l.id, l.name, COALESCE(ob.balance_kg, 0), to_char(ob.as_of_date, 'YYYY-MM-DD'),
       COALESCE(inc.kg, 0), COALESCE(inc.trips, 0), COALESCE(inc.moved, 0)
FROM locations l
LEFT JOIN LATERAL (
    SELECT balance_kg, as_of_date FROM stock_opening_balances
    WHERE location_id = l.id AND as_of_date <= $1::date ORDER BY as_of_date DESC LIMIT 1) ob ON true
LEFT JOIN LATERAL (
    SELECT sum(u.kg) AS kg, count(*) AS trips, sum(CASE WHEN u.moved THEN u.kg ELSE 0 END) AS moved FROM (
        SELECT r.net_kg AS kg, false AS moved FROM receipts r
        WHERE r.location_id = l.id AND r.tx_date <= $1::date AND (ob.as_of_date IS NULL OR r.tx_date >= ob.as_of_date)
        UNION ALL
        SELECT x.net_kg, oc.flow = 'movement' FROM outputs x JOIN output_categories oc ON oc.id = x.category_id
        WHERE x.location_id = l.id AND x.tx_date <= $1::date AND (ob.as_of_date IS NULL OR x.tx_date >= ob.as_of_date)
    ) u) inc ON true
WHERE l.is_storage
ORDER BY l.sort_order, l.id`

// stockAt is shared with the dashboard so both show the same figures.
func stockAt(r *http.Request, q querier, date string) ([]StockRow, error) {
	rows, err := q.Query(r.Context(), stockSQL, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StockRow{}
	for rows.Next() {
		var s StockRow
		if err := rows.Scan(&s.LocationID, &s.Location, &s.OpeningKg, &s.OpeningDate, &s.InKg, &s.InTrips, &s.MovedInKg); err != nil {
			return nil, err
		}
		s.StockKg = s.OpeningKg + s.InKg
		out = append(out, s)
	}
	return out, rows.Err()
}

func (h *StockHandler) List(w http.ResponseWriter, r *http.Request) {
	date, ok, err := dateParam(r, "date")
	if err != nil {
		writeProblem(w, err)
		return
	}
	if !ok {
		date = timeutil.DateOf(clock(h.Now)).Format("2006-01-02")
	}
	items, err := stockAt(r, h.Pool, date)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load stock")
		return
	}
	var total int64
	for _, s := range items {
		total += s.StockKg
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"date": date, "items": items, "total_kg": total})
}

type OpeningDTO struct {
	ID         int64  `json:"id"`
	LocationID int64  `json:"location_id"`
	Location   string `json:"location"`
	AsOfDate   string `json:"as_of_date"`
	BalanceKg  int64  `json:"balance_kg"`
	Note       string `json:"note"`
	UpdatedBy  string `json:"updated_by"`
}

const openingSelect = `SELECT b.id, b.location_id, l.name, to_char(b.as_of_date, 'YYYY-MM-DD'), b.balance_kg, b.note, u.full_name
	FROM stock_opening_balances b JOIN locations l ON l.id = b.location_id JOIN users u ON u.id = b.updated_by`

func (h *StockHandler) Openings(w http.ResponseWriter, r *http.Request) {
	rows, err := h.Pool.Query(r.Context(), openingSelect+" ORDER BY b.as_of_date DESC, l.sort_order, b.id")
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load opening balances")
		return
	}
	defer rows.Close()
	items := []OpeningDTO{}
	for rows.Next() {
		var o OpeningDTO
		if err := rows.Scan(&o.ID, &o.LocationID, &o.Location, &o.AsOfDate, &o.BalanceKg, &o.Note, &o.UpdatedBy); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load opening balances")
			return
		}
		items = append(items, o)
	}
	httpx.JSON(w, http.StatusOK, items)
}

type openingInput struct {
	LocationID int64  `json:"location_id"`
	AsOfDate   string `json:"as_of_date"`
	BalanceKg  int64  `json:"balance_kg"`
	Note       string `json:"note"`
}

// SetOpening creates or replaces the opening balance of one location on one date.
func (h *StockHandler) SetOpening(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	var in openingInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	_, err := time.Parse("2006-01-02", in.AsOfDate)
	if err != nil {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "as_of_date", "tanggal harus berformat YYYY-MM-DD")
		return
	}
	// A future opening balance would silently replace the live stock figure with a guess.
	if today := fmtDate(clock(h.Now)); in.AsOfDate > today {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "as_of_date", "tanggal saldo awal tidak boleh setelah hari ini")
		return
	}
	if in.BalanceKg < 0 || in.BalanceKg > 100_000_000 {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "balance_kg", "saldo harus antara 0 dan 100.000.000 kg")
		return
	}
	if note, err := weighing.CleanNote(in.Note); err != nil {
		writeProblem(w, err)
		return
	} else {
		in.Note = note
	}

	var out OpeningDTO
	created := false
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var storage bool
		if err := tx.QueryRow(r.Context(), "SELECT is_storage FROM locations WHERE id = $1", in.LocationID).Scan(&storage); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return store.AuditEntry{}, &weighing.Problem{Field: "location_id", Message: "lokasi tidak ditemukan"}
			}
			return store.AuditEntry{}, err
		}
		if !storage {
			return store.AuditEntry{}, &weighing.Problem{Field: "location_id", Message: "lokasi ini bukan lokasi stok (tandai sebagai penyimpanan di Master Data)"}
		}
		var old *OpeningDTO
		var o OpeningDTO
		err := tx.QueryRow(r.Context(), openingSelect+" WHERE b.location_id = $1 AND b.as_of_date = $2::date FOR UPDATE OF b", in.LocationID, in.AsOfDate).
			Scan(&o.ID, &o.LocationID, &o.Location, &o.AsOfDate, &o.BalanceKg, &o.Note, &o.UpdatedBy)
		switch {
		case err == nil:
			old = &o
		case !errors.Is(err, pgx.ErrNoRows):
			return store.AuditEntry{}, err
		}
		var id int64
		if err := tx.QueryRow(r.Context(), `
			INSERT INTO stock_opening_balances (location_id, as_of_date, balance_kg, note, created_by, updated_by)
			VALUES ($1, $2::date, $3, $4, $5, $5)
			ON CONFLICT (location_id, as_of_date) DO UPDATE
			SET balance_kg = EXCLUDED.balance_kg, note = EXCLUDED.note, updated_by = EXCLUDED.updated_by, updated_at = now()
			RETURNING id`, in.LocationID, in.AsOfDate, in.BalanceKg, in.Note, actor.ID).Scan(&id); err != nil {
			return store.AuditEntry{}, err
		}
		if err := tx.QueryRow(r.Context(), openingSelect+" WHERE b.id = $1", id).
			Scan(&out.ID, &out.LocationID, &out.Location, &out.AsOfDate, &out.BalanceKg, &out.Note, &out.UpdatedBy); err != nil {
			return store.AuditEntry{}, err
		}
		entry := store.AuditEntry{UserID: &actor.ID, Entity: "stock_opening_balances", EntityID: strconv.FormatInt(id, 10), New: out}
		if old == nil {
			created = true
			entry.Action = "create"
		} else {
			entry.Action = "update"
			entry.Old = map[string]any{"balance_kg": old.BalanceKg, "note": old.Note}
			entry.New = map[string]any{"balance_kg": out.BalanceKg, "note": out.Note}
		}
		return entry, nil
	})
	if err != nil {
		if !writeProblem(w, err) {
			httpx.Error(w, http.StatusInternalServerError, "could not save the opening balance")
		}
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpx.JSON(w, status, out)
}
