package server_test

import (
	"fmt"
	"math"
	"testing"
)

// Expected numbers below are worked out by hand from the rows created in seedDashboard, not read
// back from the code under test (H-01, H-03..H-06, H-09).
//
//	10 Nov: Fresh Waste 09:00 (S1) and 17:00 (S2), 7250 kg each; TPS 3R 10:00 (S1), 4000 kg.
//	        RDF MSW to storage 09:00 (S1) and 17:00 (S2), 17880 kg each; RDF LFW 20:00 (S2), 5000 kg.
//	        RDF MSW delivered to Indocement 18:00 (S2), 17880 kg; humus soil residue 09:30 (S1).
//	11 Nov: Fresh Waste 01:00 (S3), 7250 kg.
func (e *env) seedDashboard(f fixture) {
	e.t.Helper()
	rcpt := func(day, h int, cat int64, origin int64, in, out int) {
		e.mustCreate("/api/receipts/", f.managerTok, clone(f.receipt(day, h, 0), map[string]any{
			"category_id": cat, "origin_id": origin, "weight_in_kg": in, "weight_out_kg": out, "time_out": at(day, h, 20)}))
	}
	outp := func(day, h int, cat, loc int64, in, out int) {
		e.mustCreate("/api/outputs/", f.managerTok, clone(f.output(day, h, 0, loc), map[string]any{
			"category_id": cat, "weight_in_kg": in, "weight_out_kg": out, "time_out": at(day, h, 20)}))
	}
	rcpt(10, 9, f.catFresh, f.originCeng, 12480, 5230)
	rcpt(10, 17, f.catFresh, f.originCeng, 12480, 5230)
	rcpt(10, 10, f.catTPS, f.originCakung, 6000, 2000)
	rcpt(11, 1, f.catFresh, f.originCeng, 12480, 5230)

	lfw := e.idByName("output_categories", "RDF LFW")
	outp(10, 9, f.outRDF, f.locStorage, 13120, 31000)
	outp(10, 17, f.outRDF, f.locStorage, 13120, 31000)
	outp(10, 20, lfw, f.locStorage, 8000, 3000)
	outp(10, 18, f.outRDF, f.locOfftaker, 13120, 31000)
	outp(10, 9, f.outResidue, f.locStorage, 13120, 31000)
}

func (e *env) dash(tok, query string) map[string]any {
	e.t.Helper()
	r := e.do("GET", "/api/dashboard"+query, tok, nil)
	if r.Code != 200 {
		e.t.Fatalf("GET /api/dashboard%s: %d %s", query, r.Code, r.Body)
	}
	return r.JSON(e.t)
}

func sub(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		m = m[k].(map[string]any)
	}
	return m
}

func kg(m map[string]any, keys ...string) int    { return num(sub(m, keys...), "net_kg") }
func trips(m map[string]any, keys ...string) int { return num(sub(m, keys...), "trips") }

func TestDashboardSingleDay(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	d := e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-10")

	checks := []struct {
		name      string
		gotKg     int
		gotTrips  int
		wantKg    int
		wantTrips int
	}{
		{"fresh waste", kg(d, "totals", "fresh_waste"), trips(d, "totals", "fresh_waste"), 14500, 2},
		{"waste in", kg(d, "totals", "waste_in"), trips(d, "totals", "waste_in"), 18500, 3},
		{"rdf msw (delivery excluded)", kg(d, "totals", "rdf_msw"), trips(d, "totals", "rdf_msw"), 35760, 2},
		{"rdf lfw", kg(d, "totals", "rdf_lfw"), trips(d, "totals", "rdf_lfw"), 5000, 1},
		{"delivered", kg(d, "totals", "delivered"), trips(d, "totals", "delivered"), 17880, 1},
		{"all receipts", kg(d, "totals", "receipts"), trips(d, "totals", "receipts"), 18500, 3},
	}
	for _, c := range checks {
		if c.gotKg != c.wantKg || c.gotTrips != c.wantTrips {
			t.Errorf("%s: got %d kg / %d trips, want %d / %d", c.name, c.gotKg, c.gotTrips, c.wantKg, c.wantTrips)
		}
	}

	// Efficiency = (35760 + 5000) / 18500 * 100.
	want := 40760.0 / 18500 * 100
	if got, ok := d["efficiency_pct"].(float64); !ok || math.Abs(got-want) > 0.001 {
		t.Errorf("efficiency: got %v, want %.3f", d["efficiency_pct"], want)
	}

	shifts := d["shifts"].([]any)
	if len(shifts) != 3 {
		t.Fatalf("want 3 shifts, got %d", len(shifts))
	}
	wantFresh := []int{7250, 7250, 0}
	wantMSW := []int{17880, 17880, 0}
	for i, s := range shifts {
		sm := s.(map[string]any)
		if num(sm, "shift") != i+1 || kg(sm, "fresh_waste") != wantFresh[i] || kg(sm, "rdf_msw") != wantMSW[i] {
			t.Errorf("shift %d: %v", i+1, sm)
		}
	}
	// Cards equal the sum of the shift table (H-05).
	sum := 0
	for _, s := range shifts {
		sum += kg(s.(map[string]any), "fresh_waste")
	}
	if sum != kg(d, "totals", "fresh_waste") {
		t.Errorf("shift rows (%d) must add up to the card (%d)", sum, kg(d, "totals", "fresh_waste"))
	}

	// Production breakdown: residue is listed, deliveries are not part of it.
	flows := map[string]int{}
	for _, p := range d["production_by_category"].([]any) {
		pm := p.(map[string]any)
		flows[fmt.Sprint(pm["flow"], "/", pm["category"])] = num(pm, "net_kg")
	}
	if flows["production/RDF MSW"] != 35760 || flows["residue/RESIDU HUMUSOIL"] != 17880 || flows["production/RDF LFW"] != 5000 || len(flows) != 3 {
		t.Errorf("production breakdown: %v", flows)
	}

	off := d["deliveries_by_offtaker"].([]any)
	if len(off) != 1 || off[0].(map[string]any)["offtaker"] != "PT. INDOCEMENT TUNGGAL PRAKARSA" || num(off[0].(map[string]any), "net_kg") != 17880 {
		t.Errorf("deliveries by offtaker: %v", off)
	}

	// Fresh Waste per region: only Cengkareng (Jakarta Barat), 14500 kg, 2 trips; TPS 3R is not Fresh Waste.
	reg := d["by_region"].([]any)
	if len(reg) != 1 || reg[0].(map[string]any)["region"] != "JAKARTA BARAT" || reg[0].(map[string]any)["origin"] != "CENGKARENG" || num(reg[0].(map[string]any), "net_kg") != 14500 {
		t.Errorf("by region: %v", reg)
	}
	// No targets entered: every field is null (the UI says "target belum diatur", H-07), except the
	// efficiency target, which defaults to 90.
	tg := sub(d, "targets")
	for _, k := range []string{"waste_in_kg", "rdf_produced_kg", "rdf_delivered_kg", "operating_days", "daily_trips", "daily_vehicles"} {
		if tg[k] != nil {
			t.Errorf("target %s must be null when not set, got %v", k, tg[k])
		}
	}
	if tg["efficiency_pct"] != 90.0 {
		t.Errorf("default efficiency target: %v", tg["efficiency_pct"])
	}
}

func TestDashboardFilters(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	base := "?date_from=2026-11-10&date_to=2026-11-10"

	if d := e.dash(f.managerTok, base+"&shift=1"); kg(d, "totals", "fresh_waste") != 7250 || kg(d, "totals", "waste_in") != 11250 || kg(d, "totals", "rdf_msw") != 17880 || kg(d, "totals", "delivered") != 0 {
		t.Errorf("shift 1: %v", d["totals"])
	}
	// Region and category filters describe receipts only; production stays as it is.
	d := e.dash(f.managerTok, fmt.Sprintf("%s&region_id=%d", base, f.regionEast))
	if kg(d, "totals", "fresh_waste") != 0 || kg(d, "totals", "waste_in") != 4000 || kg(d, "totals", "rdf_msw") != 35760 {
		t.Errorf("region east: %v", d["totals"])
	}
	if d := e.dash(f.managerTok, fmt.Sprintf("%s&receipt_category_id=%d", base, f.catTPS)); kg(d, "totals", "waste_in") != 4000 {
		t.Errorf("category TPS 3R: %v", d["totals"])
	}
	if d := e.dash(f.managerTok, fmt.Sprintf("%s&origin_id=%d", base, f.originCeng)); kg(d, "totals", "waste_in") != 14500 {
		t.Errorf("origin Cengkareng: %v", d["totals"])
	}
	// Offtaker and line filters describe outputs only.
	if d := e.dash(f.managerTok, fmt.Sprintf("%s&offtaker_id=%d", base, f.locOfftaker)); kg(d, "totals", "delivered") != 17880 || kg(d, "totals", "rdf_msw") != 0 || kg(d, "totals", "fresh_waste") != 14500 {
		t.Errorf("offtaker filter: %v", d["totals"])
	}
	if d := e.dash(f.managerTok, fmt.Sprintf("%s&line_id=%d", base, f.line)); kg(d, "totals", "rdf_msw") != 35760 {
		t.Errorf("line A: %v", d["totals"])
	}
}

func TestDashboardPeriodsAndTrends(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)

	// Two days: the 01:00 receipt of the 11th is Shift 3 of the 11th, so Shift 3 only shows up here.
	d := e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-11")
	if kg(d, "totals", "fresh_waste") != 21750 || trips(d, "totals", "fresh_waste") != 3 || num(d, "operating_days") != 2 {
		t.Errorf("two days: %v operating=%v", d["totals"], d["operating_days"])
	}
	if kg(d["shifts"].([]any)[2].(map[string]any), "fresh_waste") != 7250 {
		t.Errorf("shift 3: %v", d["shifts"])
	}

	// Daily buckets for the Fresh Waste series; the TPS 3R series is its own line.
	bucketKg := map[string]int{}
	for _, p := range sub(d, "trends")["receipts"].([]any) {
		pm := p.(map[string]any)
		bucketKg[fmt.Sprint(pm["bucket"], "/", pm["series"])] = num(pm, "net_kg")
	}
	if bucketKg["2026-11-10/Fresh Waste"] != 14500 || bucketKg["2026-11-11/Fresh Waste"] != 7250 || bucketKg["2026-11-10/TPS 3R"] != 4000 || len(bucketKg) != 3 {
		t.Errorf("daily receipt trend: %v", bucketKg)
	}

	// Weekly: 10 and 11 Nov 2026 (Tue, Wed) share the week that starts Monday 9 Nov.
	d = e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-11&granularity=week")
	weekly := sub(d, "trends")["receipts"].([]any)
	got := map[string]int{}
	for _, p := range weekly {
		pm := p.(map[string]any)
		got[fmt.Sprint(pm["bucket"], "/", pm["series"])] = num(pm, "net_kg")
	}
	if got["2026-11-09/Fresh Waste"] != 21750 || len(got) != 2 {
		t.Errorf("weekly receipt trend: %v", got)
	}
	// Monthly and yearly collapse to one bucket.
	for gran, bucket := range map[string]string{"month": "2026-11-01", "year": "2026-01-01"} {
		d = e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-11&granularity="+gran)
		for _, p := range sub(d, "trends")["production"].([]any) {
			if p.(map[string]any)["bucket"] != bucket {
				t.Errorf("%s: bucket %v, want %s", gran, p.(map[string]any)["bucket"], bucket)
			}
		}
	}
	// Delivery trend is per offtaker.
	dl := sub(d, "trends")["deliveries"].([]any)
	if len(dl) != 1 || dl[0].(map[string]any)["series"] != "PT. INDOCEMENT TUNGGAL PRAKARSA" || num(dl[0].(map[string]any), "net_kg") != 17880 {
		t.Errorf("delivery trend: %v", dl)
	}
}

// H-06 and H-09: a period without data is an empty state, not an error, and efficiency never divides by zero.
func TestDashboardEmptyPeriod(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	d := e.dash(f.managerTok, "?date_from=2026-11-01&date_to=2026-11-01")
	if kg(d, "totals", "fresh_waste") != 0 || d["efficiency_pct"] != nil || num(d, "operating_days") != 0 || len(d["shifts"].([]any)) != 3 {
		t.Errorf("empty period: %v", d)
	}
	for _, k := range []string{"production_by_category", "deliveries_by_offtaker", "by_region"} {
		if a, ok := d[k].([]any); !ok || len(a) != 0 {
			t.Errorf("%s must be an empty list, got %v", k, d[k])
		}
	}
	// RDF produced but nothing received: efficiency stays null instead of infinity.
	d = e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-10&receipt_category_id=99999")
	if d["efficiency_pct"] != nil {
		t.Errorf("efficiency without received waste must be null, got %v", d["efficiency_pct"])
	}
}

func TestDashboardDefaultsToTodayAndSeesNewData(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	// "Now" is 12 Nov 18:00 Jakarta; with no parameters the dashboard shows that day (H-08).
	if d := e.dash(f.managerTok, ""); kg(d, "totals", "fresh_waste") != 0 {
		t.Fatalf("nothing yet: %v", d["totals"])
	}
	e.mustCreate("/api/receipts/", f.managerTok, f.receipt(12, 9, 0))
	d := e.dash(f.managerTok, "")
	if kg(d, "totals", "fresh_waste") != 7250 || sub(d, "period")["date_from"] != "2026-11-12" {
		t.Errorf("new receipt must show up: %v", d)
	}
}

func TestDashboardAccessAndValidation(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)

	if r := e.do("GET", "/api/dashboard", "", nil); r.Code != 401 {
		t.Errorf("no token: %d", r.Code)
	}
	// Pelihat may see the dashboard but never transaction rows.
	v := e.dash(f.viewerTok, "?date_from=2026-11-10&date_to=2026-11-10")
	if kg(v, "totals", "fresh_waste") != 14500 || len(v["latest"].([]any)) != 0 {
		t.Errorf("viewer: totals %v, latest %v", v["totals"], v["latest"])
	}
	for name, tok := range map[string]string{"manager": f.managerTok, "head": f.headTok, "admin": f.adminTok} {
		d := e.dash(tok, "?date_from=2026-11-10&date_to=2026-11-11")
		latest := d["latest"].([]any)
		if len(latest) == 0 {
			t.Errorf("%s: latest weighings missing", name)
			continue
		}
		// Newest first: the 01:00 receipt of the 11th beats everything on the 10th.
		if first := latest[0].(map[string]any); first["kind"] != "receipt" || first["tx_date"] != "2026-11-11" {
			t.Errorf("%s: newest first expected, got %v", name, first)
		}
	}
	for _, q := range []string{"?granularity=hour", "?date_from=2026-11-10&date_to=2026-11-01", "?date_from=bad", "?shift=4", "?region_id=x"} {
		if r := e.do("GET", "/api/dashboard"+q, f.managerTok, nil); r.Code != 422 {
			t.Errorf("%s: want 422, got %d %s", q, r.Code, r.Body)
		}
	}
}

// Plant filter (docs/12, section 6): categories carry msw / lfw / umum and the dashboard keeps only
// the chosen plant's rows; gabungan keeps everything. Worked out by hand from seedDashboard plus one
// BAHAN BAKU LFW feed of |40000 - 10000| = 30000 kg on 10 Nov.
func TestDashboardPlantFilter(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	feed := e.idByName("output_categories", "BAHAN BAKU LFW")
	e.mustCreate("/api/outputs/", f.managerTok, clone(f.output(10, 8, 0, f.locStorage), map[string]any{
		"category_id": feed, "weight_in_kg": 40000, "weight_out_kg": 10000, "time_out": at(10, 8, 20)}))
	q := "?date_from=2026-11-10&date_to=2026-11-10&plant="

	all := e.dash(f.managerTok, q+"gabungan")
	if all["plant"] != "gabungan" || kg(all, "totals", "lfw_feed") != 30000 || kg(all, "totals", "residue") != 17880 || kg(all, "totals", "delivered") != 17880 {
		t.Errorf("gabungan: %v", all["totals"])
	}
	if got := e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-10")["plant"]; got != "gabungan" {
		t.Errorf("default plant: %v", got)
	}

	msw := e.dash(f.managerTok, q+"msw")
	for name, want := range map[string]int{"waste_in": 18500, "rdf_msw": 35760, "rdf_lfw": 0, "delivered": 17880, "residue": 0, "lfw_feed": 0} {
		if got := kg(msw, "totals", name); got != want {
			t.Errorf("msw %s: got %d, want %d", name, got, want)
		}
	}
	if eff, _ := msw["efficiency_pct"].(float64); math.Abs(eff-35760.0/18500*100) > 0.01 {
		t.Errorf("msw efficiency: %v", msw["efficiency_pct"])
	}

	lfw := e.dash(f.managerTok, q+"lfw")
	for name, want := range map[string]int{"waste_in": 0, "rdf_msw": 0, "rdf_lfw": 5000, "delivered": 0, "residue": 17880, "lfw_feed": 30000} {
		if got := kg(lfw, "totals", name); got != want {
			t.Errorf("lfw %s: got %d, want %d", name, got, want)
		}
	}
	if eff, _ := lfw["efficiency_pct"].(float64); math.Abs(eff-5000.0/30000*100) > 0.01 {
		t.Errorf("lfw efficiency divides by the LFW feed: %v", lfw["efficiency_pct"])
	}

	if r := e.do("GET", "/api/dashboard"+q+"semua", f.managerTok, nil); r.Code != 422 {
		t.Errorf("unknown plant: %d", r.Code)
	}
}

// Driver KPI: only drivers marked internal, trips on outputs, and the other filters still apply.
// seedDashboard weighs five outputs on 10 Nov, all by YAHYA; two of them are LFW-plant categories.
func TestDashboardDriverKPI(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	q := "?date_from=2026-11-10&date_to=2026-11-10"

	if got := e.dash(f.managerTok, q)["by_driver"].([]any); len(got) != 0 {
		t.Fatalf("no driver is internal yet, got %v", got)
	}

	var other int64
	if err := e.pool.QueryRow(e.ctx(), "SELECT id FROM drivers WHERE id <> $1 ORDER BY id LIMIT 1", f.driver).Scan(&other); err != nil {
		t.Fatal(err)
	}
	e.mustCreate("/api/outputs/", f.managerTok, clone(f.output(10, 8, 0, f.locStorage), map[string]any{"driver_id": other, "time_out": at(10, 8, 20)}))
	if _, err := e.pool.Exec(e.ctx(), "UPDATE drivers SET is_internal = true WHERE id = $1", f.driver); err != nil {
		t.Fatal(err)
	}

	rows := e.dash(f.viewerTok, q)["by_driver"].([]any)
	if len(rows) != 1 {
		t.Fatalf("only the internal driver should appear: %v", rows)
	}
	if r := rows[0].(map[string]any); r["driver"] != "YAHYA" || num(r, "trips") != 5 || num(r, "net_kg") != 35760+5000+17880+17880 {
		t.Errorf("YAHYA row: %v", r)
	}
	lfw := e.dash(f.managerTok, q+"&plant=lfw")["by_driver"].([]any)
	if len(lfw) != 1 || num(lfw[0].(map[string]any), "trips") != 2 {
		t.Errorf("plant filter applies to the driver KPI: %v", lfw)
	}
}

// Per-plant blocks of the Beranda (client notes, 10 Dec 2026). Worked out by hand from
// seedDashboard plus a BAHAN BAKU LFW feed of |40000 - 10000| = 30000 kg:
//
//	MSW: raw material = Fresh Waste 14500 + TPS 3R 4000 = 18500 kg (3 trips); RDF MSW 35760 kg; no residue.
//	LFW: raw material 30000 kg; RDF LFW 5000 kg; residue 17880 kg (humus soil).
//
// Deliveries to the offtaker never count as plant production.
func TestDashboardPlantBlocks(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	feed := e.idByName("output_categories", "BAHAN BAKU LFW")
	e.mustCreate("/api/outputs/", f.managerTok, clone(f.output(10, 8, 0, f.locStorage), map[string]any{
		"category_id": feed, "weight_in_kg": 40000, "weight_out_kg": 10000, "time_out": at(10, 8, 20)}))
	q := "?date_from=2026-11-10&date_to=2026-11-10&plant="

	want := map[string][3]int{ // raw, residue, rdf
		"msw": {18500, 0, 35760},
		"lfw": {30000, 17880, 5000},
	}
	d := e.dash(f.managerTok, q+"gabungan")
	for plant, w := range want {
		got := [3]int{kg(d, "plants", plant, "raw_material"), kg(d, "plants", plant, "residue"), kg(d, "plants", plant, "rdf")}
		if got != w {
			t.Errorf("gabungan %s block: got %v, want %v", plant, got, w)
		}
	}
	if trips(d, "plants", "msw", "raw_material") != 3 {
		t.Errorf("msw raw material trips: %d", trips(d, "plants", "msw", "raw_material"))
	}
	// Under a plant filter the other plant's block is empty.
	m := e.dash(f.managerTok, q+"msw")
	if kg(m, "plants", "lfw", "raw_material") != 0 || kg(m, "plants", "lfw", "rdf") != 0 || kg(m, "plants", "msw", "rdf") != 35760 {
		t.Errorf("msw filter: %v", m["plants"])
	}
}

// Penerimaan Wilayah: Fresh Waste and TPS 3R per region and origin, always both categories in a fixed
// order, today by default. From seedDashboard on 10 Nov: Fresh Waste 7250 x2 from Cengkareng (Jakarta
// Barat); TPS 3R 4000 from Cakung (Jakarta Timur). 11 Nov adds one Fresh Waste of 7250 kg.
func TestDashboardRegions(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	get := func(tok, q string) map[string]any {
		t.Helper()
		r := e.do("GET", "/api/dashboard/regions"+q, tok, nil)
		if r.Code != 200 {
			t.Fatalf("regions%s: %d %s", q, r.Code, r.Body)
		}
		return r.JSON(t)
	}
	d := get(f.viewerTok, "?date_from=2026-11-10&date_to=2026-11-10")
	cats := d["categories"].([]any)
	if len(cats) != 2 || cats[0].(map[string]any)["category"] != "Fresh Waste" || cats[1].(map[string]any)["category"] != "TPS 3R" {
		t.Fatalf("categories: %v", cats)
	}
	fw, tps := cats[0].(map[string]any), cats[1].(map[string]any)
	if kg(fw, "total") != 14500 || trips(fw, "total") != 2 || kg(tps, "total") != 4000 {
		t.Errorf("totals: %v %v", fw["total"], tps["total"])
	}
	fwr := fw["regions"].([]any)
	if len(fwr) != 1 || fwr[0].(map[string]any)["region"] != "JAKARTA BARAT" || num(fwr[0].(map[string]any), "net_kg") != 14500 {
		t.Errorf("fresh waste regions: %v", fwr)
	}
	org := fwr[0].(map[string]any)["origins"].([]any)
	if len(org) != 1 || org[0].(map[string]any)["origin"] != "CENGKARENG" || num(org[0].(map[string]any), "trips") != 2 {
		t.Errorf("fresh waste origins: %v", org)
	}
	if r := tps["regions"].([]any); len(r) != 1 || r[0].(map[string]any)["region"] != "JAKARTA TIMUR" {
		t.Errorf("tps 3r regions: %v", r)
	}

	// A range adds the 11 Nov receipt; a quiet day still returns both (empty) categories.
	if got := kg(get(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-11")["categories"].([]any)[0].(map[string]any), "total"); got != 21750 {
		t.Errorf("two days of fresh waste: %d", got)
	}
	quiet := get(f.managerTok, "?date_from=2026-01-01&date_to=2026-01-01")["categories"].([]any)
	if len(quiet) != 2 || len(quiet[0].(map[string]any)["regions"].([]any)) != 0 {
		t.Errorf("quiet day: %v", quiet)
	}
	if r := e.do("GET", "/api/dashboard/regions", "", nil); r.Code != 401 {
		t.Errorf("no login: %d", r.Code)
	}
	if r := e.do("GET", "/api/dashboard/regions?date_from=2026-11-11&date_to=2026-11-10", f.managerTok, nil); r.Code != 422 {
		t.Errorf("reversed range: %d", r.Code)
	}
}
