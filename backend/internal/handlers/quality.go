package handlers

import (
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/editrules"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
	"timbangan/internal/weighing"
)

// QualityHandler: the daily RDF quality score per plant for the trend chart (7 days by default). The 0.0-10.0 scale and
// the one-value-per-day-and-plant rule are recommendations awaiting the client (open question Q18).
type QualityHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type QualityPoint struct {
	Date  string   `json:"date"`
	Score *float64 `json:"score"` // nil when nobody entered a value that day
}

// Get returns `days` points (default 7) ending on `end` (default today), oldest first. plant is
// msw, lfw or gabungan (default): the average of the plants that have a value that day.
func (h *QualityHandler) Get(w http.ResponseWriter, r *http.Request) {
	plant := r.URL.Query().Get("plant")
	if plant == "" {
		plant = "gabungan"
	}
	if plant != "gabungan" && plant != "msw" && plant != "lfw" {
		writeProblem(w, &weighing.Problem{Field: "plant", Message: "plant harus msw, lfw atau gabungan"})
		return
	}
	end := timeutil.DateOf(clock(h.Now))
	if v, ok, err := dateParam(r, "end"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		end, _ = time.ParseInLocation("2006-01-02", v, timeutil.Location)
	}
	days := 7
	if n, ok, err := intParam(r, "days"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		// 31 covers the longest choice in the UI (30 days) with room for a month; more only makes the chart unreadable.
		if n < 1 || n > 31 {
			writeProblem(w, &weighing.Problem{Field: "days", Message: "days harus antara 1 dan 31"})
			return
		}
		days = int(n)
	}
	start := end.AddDate(0, 0, -(days - 1))

	rows, err := h.Pool.Query(r.Context(), `SELECT to_char(tx_date, 'YYYY-MM-DD'), avg(score)::float8
		FROM quality_trends WHERE tx_date BETWEEN $1::date AND $2::date AND ($3 = 'gabungan' OR plant = $3)
		GROUP BY tx_date`, start.Format("2006-01-02"), end.Format("2006-01-02"), plant)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the quality trend")
		return
	}
	defer rows.Close()
	byDate := map[string]float64{}
	for rows.Next() {
		var d string
		var s float64
		if err := rows.Scan(&d, &s); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the quality trend")
			return
		}
		byDate[d] = math.Round(s*10) / 10
	}
	points := make([]QualityPoint, 0, days)
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		p := QualityPoint{Date: d}
		if s, ok := byDate[d]; ok {
			p.Score = &s
		}
		points = append(points, p)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"plant": plant, "points": points})
}

type qualityInput struct {
	TxDate string  `json:"tx_date"`
	Plant  string  `json:"plant"`
	Score  float64 `json:"score"`
}

// Put sets the score of one plant on one date (creates or replaces). Dates in the future are
// refused, and the same edit window as transactions applies to the role.
func (h *QualityHandler) Put(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	var in qualityInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	now := clock(h.Now)
	switch {
	case !validDate(in.TxDate):
		writeProblem(w, &weighing.Problem{Field: "tx_date", Message: "tanggal harus berformat YYYY-MM-DD"})
		return
	case in.Plant != "msw" && in.Plant != "lfw":
		writeProblem(w, &weighing.Problem{Field: "plant", Message: "plant harus msw atau lfw"})
		return
	case math.IsNaN(in.Score) || in.Score < 0 || in.Score > 10:
		writeProblem(w, &weighing.Problem{Field: "score", Message: "skor harus antara 0 dan 10"})
		return
	}
	day, _ := time.ParseInLocation("2006-01-02", in.TxDate, timeutil.Location)
	if day.After(timeutil.DateOf(now)) {
		writeProblem(w, &weighing.Problem{Field: "tx_date", Message: "tanggal tidak boleh di masa depan"})
		return
	}
	if d := editrules.Check(actor.Role, day, now); d != editrules.Allowed {
		decideEdit(w, d, "mengubah skor kualitas tanggal ini")
		return
	}
	score := math.Round(in.Score*10) / 10
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var before *float64
		err := tx.QueryRow(r.Context(), "SELECT score::float8 FROM quality_trends WHERE tx_date = $1::date AND plant = $2 FOR UPDATE", in.TxDate, in.Plant).Scan(&before)
		if err != nil && err != pgx.ErrNoRows {
			return store.AuditEntry{}, err
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO quality_trends (tx_date, plant, score, created_by, updated_by) VALUES ($1::date, $2, $3, $4, $4)
			ON CONFLICT (tx_date, plant) DO UPDATE SET score = EXCLUDED.score, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			in.TxDate, in.Plant, score, actor.ID); err != nil {
			return store.AuditEntry{}, err
		}
		e := store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "quality_trends", EntityID: in.TxDate + ":" + in.Plant,
			New: map[string]any{"tx_date": in.TxDate, "plant": in.Plant, "score": score}}
		if before != nil {
			e.Action, e.Old = "update", map[string]any{"score": *before}
		}
		return e, nil
	})
	if err != nil {
		failTx(w, err, "could not save the quality score")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"tx_date": in.TxDate, "plant": in.Plant, "score": score})
}
