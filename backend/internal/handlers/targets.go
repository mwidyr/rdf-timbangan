package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/targets"
)

// TargetsHandler: one row of targets per calendar month, edited in Pengaturan -> Target.
type TargetsHandler struct {
	Pool *pgxpool.Pool
}

const targetCols = `waste_in_kg, rdf_produced_kg, rdf_delivered_kg, operating_days, daily_rdf_msw_kg, daily_rdf_lfw_kg,
	daily_trips, daily_vehicles, efficiency_pct::float8`

func scanTarget(row pgx.Row) (targets.Values, error) {
	var v targets.Values
	err := row.Scan(&v.WasteInKg, &v.RDFProducedKg, &v.RDFDeliveredKg, &v.OperatingDays, &v.DailyRDFMSWKg, &v.DailyRDFLFWKg,
		&v.DailyTrips, &v.DailyVehicles, &v.EfficiencyPct)
	return v, err
}

// loadTargets returns every month's targets keyed by the first day of the month.
func loadTargets(ctx context.Context, q querier) (map[string]targets.Values, error) {
	rows, err := q.Query(ctx, "SELECT to_char(month, 'YYYY-MM-DD'), "+targetCols+" FROM targets")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]targets.Values{}
	for rows.Next() {
		var m string
		var v targets.Values
		if err := rows.Scan(&m, &v.WasteInKg, &v.RDFProducedKg, &v.RDFDeliveredKg, &v.OperatingDays, &v.DailyRDFMSWKg, &v.DailyRDFLFWKg,
			&v.DailyTrips, &v.DailyVehicles, &v.EfficiencyPct); err != nil {
			return nil, err
		}
		out[m] = v
	}
	return out, rows.Err()
}

// Get returns the targets of one month ("2026-11"); all fields null when none were entered.
func (h *TargetsHandler) Get(w http.ResponseWriter, r *http.Request) {
	month, ok := parseMonth(w, chi.URLParam(r, "month"))
	if !ok {
		return
	}
	v, err := scanTarget(h.Pool.QueryRow(r.Context(), "SELECT "+targetCols+" FROM targets WHERE month = $1::date", month))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusInternalServerError, "could not load targets")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"month": month[:7], "targets": v})
}

func parseMonth(w http.ResponseWriter, s string) (string, bool) {
	t, err := time.Parse("2006-01", s)
	if err != nil {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "month", "bulan harus berformat YYYY-MM")
		return "", false
	}
	return t.Format("2006-01-02"), true
}

func validTargets(v targets.Values) error {
	neg := func(p *int64) bool { return p != nil && (*p < 0 || *p > 100_000_000_000) }
	negI := func(p *int, max int) bool { return p != nil && (*p < 0 || *p > max) }
	switch {
	case neg(v.WasteInKg):
		return field("waste_in_kg")
	case neg(v.RDFProducedKg):
		return field("rdf_produced_kg")
	case neg(v.RDFDeliveredKg):
		return field("rdf_delivered_kg")
	case neg(v.DailyRDFMSWKg):
		return field("daily_rdf_msw_kg")
	case neg(v.DailyRDFLFWKg):
		return field("daily_rdf_lfw_kg")
	case negI(v.OperatingDays, 31):
		return &fieldErr{"operating_days", "hari operasi harus antara 0 dan 31"}
	case negI(v.DailyTrips, 100000):
		return field("daily_trips")
	case negI(v.DailyVehicles, 100000):
		return field("daily_vehicles")
	case v.EfficiencyPct != nil && (*v.EfficiencyPct < 0 || *v.EfficiencyPct > 100):
		return &fieldErr{"efficiency_pct", "efisiensi harus antara 0 dan 100"}
	}
	return nil
}

type fieldErr struct{ f, m string }

func (e *fieldErr) Error() string { return e.m }
func field(name string) error     { return &fieldErr{name, "angka tidak boleh negatif"} }

// Put replaces the targets of one month. Empty fields mean "not set".
func (h *TargetsHandler) Put(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	month, ok := parseMonth(w, chi.URLParam(r, "month"))
	if !ok {
		return
	}
	var in targets.Values
	if !httpx.Decode(w, r, &in) {
		return
	}
	if err := validTargets(in); err != nil {
		var fe *fieldErr
		if errors.As(err, &fe) {
			httpx.FieldError(w, http.StatusUnprocessableEntity, fe.f, fe.m)
			return
		}
	}
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		before, err := scanTarget(tx.QueryRow(r.Context(), "SELECT "+targetCols+" FROM targets WHERE month = $1::date FOR UPDATE", month))
		existed := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return store.AuditEntry{}, err
		}
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO targets (month, waste_in_kg, rdf_produced_kg, rdf_delivered_kg, operating_days, daily_rdf_msw_kg, daily_rdf_lfw_kg,
			                     daily_trips, daily_vehicles, efficiency_pct, updated_by)
			VALUES ($1::date, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			ON CONFLICT (month) DO UPDATE SET waste_in_kg = EXCLUDED.waste_in_kg, rdf_produced_kg = EXCLUDED.rdf_produced_kg,
			  rdf_delivered_kg = EXCLUDED.rdf_delivered_kg, operating_days = EXCLUDED.operating_days,
			  daily_rdf_msw_kg = EXCLUDED.daily_rdf_msw_kg, daily_rdf_lfw_kg = EXCLUDED.daily_rdf_lfw_kg,
			  daily_trips = EXCLUDED.daily_trips, daily_vehicles = EXCLUDED.daily_vehicles,
			  efficiency_pct = EXCLUDED.efficiency_pct, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			month, in.WasteInKg, in.RDFProducedKg, in.RDFDeliveredKg, in.OperatingDays, in.DailyRDFMSWKg, in.DailyRDFLFWKg,
			in.DailyTrips, in.DailyVehicles, in.EfficiencyPct, actor.ID); err != nil {
			return store.AuditEntry{}, err
		}
		e := store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "targets", EntityID: month[:7], New: in}
		if existed {
			e.Action, e.Old = "update", before
		}
		return e, nil
	})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not save the targets")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"month": month[:7], "targets": in})
}
