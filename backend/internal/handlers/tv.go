package handlers

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
)

// TVHandler serves the videotron screens: one public, read-only summary of today's production per
// plant, guarded by a per-screen token instead of a login (docs/05-dashboard-spec.md section 4).
type TVHandler struct {
	Pool           *pgxpool.Pool
	Now            func() time.Time
	RefreshSeconds int
}

type tvFigure struct {
	NetKg int64 `json:"net_kg"`
	Trips int64 `json:"trips"`
}

type TVSummary struct {
	Name           string   `json:"name"`
	Plant          string   `json:"plant"`
	Date           string   `json:"date"`
	UpdatedAt      string   `json:"updated_at"`
	RefreshSeconds int      `json:"refresh_seconds"`
	Incoming       tvFigure `json:"incoming"`   // raw material in: waste received (MSW) or landfill-mining feed (LFW)
	Processing     tvFigure `json:"processing"` // intermediate products and residue made today
	Output         tvFigure `json:"output"`     // final RDF produced (not yet delivered)
}

// Get answers GET /api/tv/{slug} with the screen token in the X-Screen-Token header. The token is
// deliberately not accepted in the query string: request logs (backend and nginx) record the whole
// URL, so a token in it would end up in them. A wrong slug and a wrong token look the same (403), so
// the endpoint does not reveal which screens exist.
func (h *TVHandler) Get(w http.ResponseWriter, r *http.Request) {
	var name, plant, token string
	err := h.Pool.QueryRow(r.Context(), "SELECT name, plant, token FROM tv_screens WHERE slug = $1", chiParam(r, "slug")).Scan(&name, &plant, &token)
	given := r.Header.Get("X-Screen-Token")
	if err != nil || given == "" || subtle.ConstantTimeCompare([]byte(given), []byte(token)) != 1 {
		httpx.Error(w, http.StatusForbidden, "tautan layar tidak valid")
		return
	}

	now := clock(h.Now)
	today := timeutil.DateOf(now).Format("2006-01-02")
	out := TVSummary{Name: name, Plant: plant, Date: today, UpdatedAt: now.In(timeutil.Location).Format(time.RFC3339), RefreshSeconds: h.RefreshSeconds}

	// Raw material: waste-in receipts of the plant plus the LFW feed output category.
	if err := h.Pool.QueryRow(r.Context(), `SELECT count(*), COALESCE(sum(t.net_kg), 0)
		FROM receipts t JOIN receipt_categories rc ON rc.id = t.category_id
		WHERE t.tx_date = $1::date AND rc.counts_as_waste_in AND ($2 = 'gabungan' OR rc.plant = $2)`, today, plant).Scan(&out.Incoming.Trips, &out.Incoming.NetKg); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the screen")
		return
	}
	rows, err := h.Pool.Query(r.Context(), `SELECT
			CASE WHEN upper(oc.name) = 'BAHAN BAKU LFW' THEN 'incoming'
			     WHEN upper(oc.name) IN ('RDF MSW', 'RDF LFW') THEN 'output'
			     ELSE 'processing' END,
			count(*), COALESCE(sum(t.net_kg), 0)
		FROM outputs t JOIN output_categories oc ON oc.id = t.category_id JOIN locations l ON l.id = t.location_id
		WHERE t.tx_date = $1::date AND NOT l.is_offtaker AND oc.flow IN ('production', 'residue', 'dual_process')
		  AND ($2 = 'gabungan' OR oc.plant = $2)
		GROUP BY 1`, today, plant)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the screen")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var f tvFigure
		if err := rows.Scan(&kind, &f.Trips, &f.NetKg); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the screen")
			return
		}
		switch kind {
		case "incoming":
			out.Incoming.Trips += f.Trips
			out.Incoming.NetKg += f.NetKg
		case "output":
			out.Output = f
		default:
			out.Processing = f
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, out)
}

type TVScreenDTO struct {
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Plant     string    `json:"plant"`
	Token     string    `json:"token"`
	RotatedAt time.Time `json:"rotated_at"`
}

// List shows every screen with its token (Pengawas only; the router enforces it).
func (h *TVHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.Pool.Query(r.Context(), "SELECT slug, name, plant, token, rotated_at FROM tv_screens ORDER BY slug")
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the screens")
		return
	}
	defer rows.Close()
	items := []TVScreenDTO{}
	for rows.Next() {
		var d TVScreenDTO
		if err := rows.Scan(&d.Slug, &d.Name, &d.Plant, &d.Token, &d.RotatedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the screens")
			return
		}
		items = append(items, d)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

// Rotate replaces a screen's token; the old link stops working at once. The audit row records that
// a rotation happened, never the tokens themselves.
func (h *TVHandler) Rotate(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	slug := chiParam(r, "slug")
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not create a token")
		return
	}
	token := hex.EncodeToString(raw)
	var out TVScreenDTO
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		if err := tx.QueryRow(r.Context(), `UPDATE tv_screens SET token = $2, rotated_at = now() WHERE slug = $1
			RETURNING slug, name, plant, token, rotated_at`, slug, token).Scan(&out.Slug, &out.Name, &out.Plant, &out.Token, &out.RotatedAt); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "update", Entity: "tv_screens", EntityID: slug, New: map[string]any{"token_rotated": true}}, nil
	})
	if err != nil {
		failTx(w, err, "could not rotate the token")
		return
	}
	httpx.JSON(w, http.StatusOK, out)
}
