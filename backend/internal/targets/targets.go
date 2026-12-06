// Package targets turns the monthly target rows into the target for an arbitrary date range.
package targets

import (
	"math"
	"time"
)

// DefaultEfficiencyPct applies when no month sets its own (docs/05-dashboard-spec.md).
const DefaultEfficiencyPct = 90.0

// Values are the targets of one month, or the result for a range. nil means "not set"; the UI then
// says "target belum diatur" instead of showing 0%.
type Values struct {
	WasteInKg      *int64   `json:"waste_in_kg"`
	RDFProducedKg  *int64   `json:"rdf_produced_kg"`
	RDFDeliveredKg *int64   `json:"rdf_delivered_kg"`
	OperatingDays  *int     `json:"operating_days"`
	DailyRDFMSWKg  *int64   `json:"daily_rdf_msw_kg"`
	DailyRDFLFWKg  *int64   `json:"daily_rdf_lfw_kg"`
	DailyTrips     *int     `json:"daily_trips"`
	DailyVehicles  *int     `json:"daily_vehicles"`
	EfficiencyPct  *float64 `json:"efficiency_pct"`
}

// ForRange computes the target for the inclusive dates from..to. `months` is keyed by the first day
// of the month ("2026-11-01").
//
//   - Monthly targets are prorated by days: a range covering 10 of 30 days gets a third of the target.
//   - Daily targets are multiplied by the number of days in the range.
//   - If any month the range touches lacks a value, the result for that field is nil: a partial sum
//     would silently understate the target.
//   - Efficiency is a ratio, not an amount: it takes the value of the last month in the range, and
//     falls back to DefaultEfficiencyPct.
func ForRange(months map[string]Values, from, to time.Time) Values {
	var out Values
	if to.Before(from) {
		return out
	}
	type part struct {
		v         Values
		days, dim int
		present   bool
	}
	var parts []part
	for m := firstOfMonth(from); !m.After(to); m = m.AddDate(0, 1, 0) {
		end := m.AddDate(0, 1, -1)
		lo, hi := maxT(m, from), minT(end, to)
		v, ok := months[m.Format("2006-01-02")]
		parts = append(parts, part{v: v, days: int(hi.Sub(lo).Hours()/24) + 1, dim: end.Day(), present: ok})
	}
	total := func(get func(Values) *float64, daily bool) *float64 {
		sum := 0.0
		for _, p := range parts {
			if !p.present {
				return nil
			}
			x := get(p.v)
			if x == nil {
				return nil
			}
			if daily {
				sum += *x * float64(p.days)
			} else {
				sum += *x * float64(p.days) / float64(p.dim)
			}
		}
		return &sum
	}
	i64 := func(get func(Values) *int64) func(Values) *float64 {
		return func(v Values) *float64 {
			if p := get(v); p != nil {
				f := float64(*p)
				return &f
			}
			return nil
		}
	}
	i := func(get func(Values) *int) func(Values) *float64 {
		return func(v Values) *float64 {
			if p := get(v); p != nil {
				f := float64(*p)
				return &f
			}
			return nil
		}
	}
	asI64 := func(f *float64) *int64 {
		if f == nil {
			return nil
		}
		n := int64(math.Round(*f))
		return &n
	}
	asInt := func(f *float64) *int {
		if f == nil {
			return nil
		}
		n := int(math.Round(*f))
		return &n
	}
	out.WasteInKg = asI64(total(i64(func(v Values) *int64 { return v.WasteInKg }), false))
	out.RDFProducedKg = asI64(total(i64(func(v Values) *int64 { return v.RDFProducedKg }), false))
	out.RDFDeliveredKg = asI64(total(i64(func(v Values) *int64 { return v.RDFDeliveredKg }), false))
	out.OperatingDays = asInt(total(i(func(v Values) *int { return v.OperatingDays }), false))
	out.DailyRDFMSWKg = asI64(total(i64(func(v Values) *int64 { return v.DailyRDFMSWKg }), true))
	out.DailyRDFLFWKg = asI64(total(i64(func(v Values) *int64 { return v.DailyRDFLFWKg }), true))
	out.DailyTrips = asInt(total(i(func(v Values) *int { return v.DailyTrips }), true))
	out.DailyVehicles = asInt(total(i(func(v Values) *int { return v.DailyVehicles }), true))

	eff := DefaultEfficiencyPct
	if last := parts[len(parts)-1]; last.present && last.v.EfficiencyPct != nil {
		eff = *last.v.EfficiencyPct
	}
	out.EfficiencyPct = &eff
	return out
}

func firstOfMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}
func maxT(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
func minT(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
