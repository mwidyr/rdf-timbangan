package targets

import (
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}
func i64(n int64) *int64   { return &n }
func in(n int) *int        { return &n }
func f(x float64) *float64 { return &x }

var nov = Values{WasteInKg: i64(3_000_000), RDFProducedKg: i64(1_500_000), RDFDeliveredKg: i64(900_000), OperatingDays: in(30),
	DailyRDFMSWKg: i64(500_000), DailyRDFLFWKg: i64(100_000), DailyTrips: in(200), DailyVehicles: in(150)}

func TestFullMonthIsTheMonthlyTarget(t *testing.T) {
	r := ForRange(map[string]Values{"2026-11-01": nov}, d("2026-11-01"), d("2026-11-30"))
	if *r.WasteInKg != 3_000_000 || *r.RDFProducedKg != 1_500_000 || *r.OperatingDays != 30 {
		t.Errorf("%+v", r)
	}
	// Daily targets multiply by the days in the range: 30 x 200 trips.
	if *r.DailyTrips != 6000 || *r.DailyRDFMSWKg != 15_000_000 {
		t.Errorf("daily x days: %d trips, %d kg", *r.DailyTrips, *r.DailyRDFMSWKg)
	}
}

func TestPartOfAMonthIsProrated(t *testing.T) {
	// 10 of 30 days: a third of 3.000.000 kg.
	r := ForRange(map[string]Values{"2026-11-01": nov}, d("2026-11-01"), d("2026-11-10"))
	if *r.WasteInKg != 1_000_000 || *r.OperatingDays != 10 {
		t.Errorf("%d kg, %d days", *r.WasteInKg, *r.OperatingDays)
	}
	// One day: daily target as is.
	r = ForRange(map[string]Values{"2026-11-01": nov}, d("2026-11-12"), d("2026-11-12"))
	if *r.DailyRDFMSWKg != 500_000 || *r.DailyTrips != 200 || *r.WasteInKg != 100_000 {
		t.Errorf("one day: %+v", r)
	}
}

func TestRangeAcrossMonths(t *testing.T) {
	dec := Values{WasteInKg: i64(3_100_000), DailyTrips: in(100)}
	months := map[string]Values{"2026-11-01": nov, "2026-12-01": dec}
	// 25-30 Nov (6 days of 30) + 1-5 Dec (5 days of 31).
	r := ForRange(months, d("2026-11-25"), d("2026-12-05"))
	if want := int64(600_000 + 500_000); *r.WasteInKg != want {
		t.Errorf("waste: %d, want %d", *r.WasteInKg, want)
	}
	if want := 6*200 + 5*100; *r.DailyTrips != want {
		t.Errorf("trips: %d, want %d", *r.DailyTrips, want)
	}
	// December has no RDF target: a partial sum would understate it, so the result is "not set".
	if r.RDFProducedKg != nil {
		t.Errorf("a month without a value must make the whole range unset, got %d", *r.RDFProducedKg)
	}
}

func TestNotSetStaysNil(t *testing.T) {
	r := ForRange(map[string]Values{}, d("2026-11-01"), d("2026-11-30"))
	if r.WasteInKg != nil || r.OperatingDays != nil || r.DailyTrips != nil || r.DailyRDFMSWKg != nil {
		t.Errorf("no row means every target is not set: %+v", r)
	}
	// An explicit 0 is a value, not "not set".
	zero := Values{WasteInKg: i64(0)}
	if r := ForRange(map[string]Values{"2026-11-01": zero}, d("2026-11-01"), d("2026-11-30")); r.WasteInKg == nil || *r.WasteInKg != 0 {
		t.Errorf("0 must stay 0: %+v", r.WasteInKg)
	}
}

func TestEfficiencyDefaultsTo90AndUsesTheLastMonth(t *testing.T) {
	if r := ForRange(nil, d("2026-11-01"), d("2026-11-30")); *r.EfficiencyPct != 90 {
		t.Errorf("default: %v", *r.EfficiencyPct)
	}
	months := map[string]Values{"2026-11-01": {EfficiencyPct: f(80)}, "2026-12-01": {EfficiencyPct: f(95)}}
	if r := ForRange(months, d("2026-11-20"), d("2026-12-10")); *r.EfficiencyPct != 95 {
		t.Errorf("last month wins: %v", *r.EfficiencyPct)
	}
	if r := ForRange(months, d("2026-11-20"), d("2026-11-25")); *r.EfficiencyPct != 80 {
		t.Errorf("single month: %v", *r.EfficiencyPct)
	}
}

func TestLeapYearFebruary(t *testing.T) {
	feb := Values{WasteInKg: i64(2_900_000)}
	// 2028 is a leap year: 29 days, so 1-29 Feb is exactly the monthly target.
	if r := ForRange(map[string]Values{"2028-02-01": feb}, d("2028-02-01"), d("2028-02-29")); *r.WasteInKg != 2_900_000 {
		t.Errorf("%d", *r.WasteInKg)
	}
}
