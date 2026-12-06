package server_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
)

func (e *env) putOpening(tok string, loc int64, date string, kg int, note string) resp {
	return e.do("PUT", "/api/stock/openings/", tok, map[string]any{"location_id": loc, "as_of_date": date, "balance_kg": kg, "note": note})
}

func stockOf(m map[string]any, name string) map[string]any {
	for _, it := range m["items"].([]any) {
		if im := it.(map[string]any); im["location"] == name {
			return im
		}
	}
	return nil
}

// I-01, I-03, I-04: stock = latest opening balance + what landed afterwards.
func TestStockIsOpeningPlusIncoming(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f) // 10 Nov: 17880 + 17880 + 5000 + 17880 kg land in GUDANG BARU in 4 trips
	// A receipt that is delivered to the storage, and a "Move Material" entry into another one.
	e.mustCreate("/api/receipts/", f.managerTok, clone(f.receipt(10, 12, 0), map[string]any{"location_id": f.locStorage})) // +7250
	lama := e.idByName("locations", "GUDANG LAMA")
	e.mustCreate("/api/outputs/", f.managerTok, clone(f.output(10, 13, 0, lama), map[string]any{"category_id": e.idByName("output_categories", "Move Material A to B"), "weight_in_kg": 4000, "weight_out_kg": 1000})) // +3000
	// An old entry from before the opening balance.
	e.mustCreate("/api/outputs/", f.managerTok, clone(f.output(1, 9, 0, f.locStorage), map[string]any{"weight_in_kg": 3000, "weight_out_kg": 1000})) // +2000 on 1 Nov

	get := func(date string) map[string]any {
		r := e.do("GET", "/api/stock?date="+date, f.viewerTok, nil) // Pelihat may read stock
		if r.Code != 200 {
			t.Fatalf("GET stock %s: %d %s", date, r.Code, r.Body)
		}
		return r.JSON(t)
	}

	// Without an opening balance everything counts: 58640 + 7250 + 2000.
	s := stockOf(get("2026-11-10"), "GUDANG BARU")
	if num(s, "opening_kg") != 0 || s["opening_date"] != nil || num(s, "in_kg") != 67890 || num(s, "stock_kg") != 67890 || num(s, "in_trips") != 6 {
		t.Errorf("no opening balance: %v", s)
	}

	// Opening balance of 10.000 kg on 5 Nov: the entry of 1 Nov no longer counts.
	if r := e.putOpening(f.headTok, f.locStorage, "2026-11-05", 10000, "stok fisik"); r.Code != 201 {
		t.Fatalf("create opening: %d %s", r.Code, r.Body)
	}
	g := get("2026-11-10")
	s = stockOf(g, "GUDANG BARU")
	if num(s, "opening_kg") != 10000 || s["opening_date"] != "2026-11-05" || num(s, "in_kg") != 65890 || num(s, "stock_kg") != 75890 {
		t.Errorf("with opening balance: %v", s)
	}
	// Before the opening date the balance does not apply yet.
	if s := stockOf(get("2026-11-04"), "GUDANG BARU"); num(s, "opening_kg") != 0 || num(s, "in_kg") != 2000 {
		t.Errorf("4 Nov: %v", s)
	}
	// The same day as the opening counts (opening is the start of the day); the day before shows nothing new.
	if s := stockOf(get("2026-11-05"), "GUDANG BARU"); num(s, "stock_kg") != 10000 {
		t.Errorf("5 Nov: %v", s)
	}

	// Move Material counts as incoming at the destination and is shown separately (I-03).
	if l := stockOf(g, "GUDANG LAMA"); num(l, "in_kg") != 3000 || num(l, "moved_in_kg") != 3000 {
		t.Errorf("movement: %v", l)
	}
	// A storage location without transactions is listed with 0 (I-04); non-storage locations are not.
	if z := stockOf(g, "PLTSA"); z == nil || num(z, "stock_kg") != 0 {
		t.Errorf("empty location: %v", z)
	}
	if stockOf(g, "BUNKER MSW") != nil || stockOf(g, "PT. INDOCEMENT TUNGGAL PRAKARSA") != nil {
		t.Error("only storage locations belong in the stock list")
	}
	if len(g["items"].([]any)) != 6 {
		t.Errorf("want the 6 storage locations, got %d", len(g["items"].([]any)))
	}
	total := 0
	for _, it := range g["items"].([]any) {
		total += num(it.(map[string]any), "stock_kg")
	}
	if num(g, "total_kg") != total {
		t.Errorf("total %v != sum %d", g["total_kg"], total)
	}

	// The dashboard reports the same stock at the end of its period.
	d := e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-10")
	if num(d, "stock_total_kg") != total {
		t.Errorf("dashboard stock %v, stock page %d", d["stock_total_kg"], total)
	}
}

// I-02: changing an opening balance changes the stock and is audited.
func TestOpeningBalanceEditAudited(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	r := e.putOpening(f.managerTok, f.locStorage, "2026-11-01", 5000, "")
	if r.Code != 201 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	id := fmt.Sprint(r.JSON(t)["id"])
	if r := e.putOpening(f.headTok, f.locStorage, "2026-11-01", 8000, "koreksi"); r.Code != 200 || r.JSON(t)["id"] == nil || fmt.Sprint(r.JSON(t)["id"]) != id {
		t.Fatalf("a second PUT for the same location and date must update the same row: %d %s", r.Code, r.Body)
	}
	if s := stockOf(e.do("GET", "/api/stock?date=2026-11-02", f.managerTok, nil).JSON(t), "GUDANG BARU"); num(s, "stock_kg") != 8000 {
		t.Errorf("stock must follow the edited balance: %v", s)
	}
	if e.auditCount(`entity='stock_opening_balances' AND entity_id=$1 AND action='create'`, id) != 1 ||
		e.auditCount(`entity='stock_opening_balances' AND entity_id=$1 AND action='update' AND old_values->>'balance_kg'='5000' AND new_values->>'balance_kg'='8000'`, id) != 1 {
		t.Error("create and update must each be audited with old and new balance")
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM stock_opening_balances").Scan(&n); err != nil || n != 1 {
		t.Errorf("one row expected, got %d (%v)", n, err)
	}
	var list []map[string]any
	if err := json.Unmarshal(e.do("GET", "/api/stock/openings/", f.headTok, nil).Body, &list); err != nil || len(list) != 1 {
		t.Errorf("openings list: %v", list)
	}
}

func TestOpeningBalanceValidationAndRoles(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	for name, tok := range map[string]string{"admin": f.adminTok, "viewer": f.viewerTok} {
		if r := e.putOpening(tok, f.locStorage, "2026-11-01", 1, ""); r.Code != 403 {
			t.Errorf("%s may not set opening balances: %d", name, r.Code)
		}
		if r := e.do("GET", "/api/stock/openings/", tok, nil); r.Code != 403 {
			t.Errorf("%s may not list opening balances: %d", name, r.Code)
		}
	}
	if r := e.do("GET", "/api/stock", "", nil); r.Code != 401 {
		t.Errorf("stock without login: %d", r.Code)
	}
	cases := map[string]resp{
		"not a storage location": e.putOpening(f.managerTok, f.locBunker, "2026-11-01", 1, ""),
		"unknown location":       e.putOpening(f.managerTok, 999999, "2026-11-01", 1, ""),
		"negative balance":       e.putOpening(f.managerTok, f.locStorage, "2026-11-01", -1, ""),
		"bad date":               e.putOpening(f.managerTok, f.locStorage, "01-11-2026", 1, ""),
		"note too long":          e.putOpening(f.managerTok, f.locStorage, "2026-11-01", 1, string(make([]byte, 256))),
	}
	for name, r := range cases {
		if r.Code != 422 {
			t.Errorf("%s: want 422, got %d %s", name, r.Code, r.Body)
		}
	}
	if r := e.do("GET", "/api/stock?date=x", f.managerTok, nil); r.Code != 422 {
		t.Errorf("bad stock date: %d", r.Code)
	}
	if e.auditCount(`entity='stock_opening_balances'`) != 0 {
		t.Error("rejected requests must leave no audit rows")
	}
}

// H-07 and the Target settings: monthly targets feed the dashboard, prorated by days.
func TestTargetsFeedTheDashboard(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	body := map[string]any{"waste_in_kg": 3000000, "rdf_produced_kg": 1500000, "rdf_delivered_kg": 900000, "operating_days": 30,
		"daily_rdf_msw_kg": 500000, "daily_trips": 200, "daily_vehicles": 150, "efficiency_pct": 85.5}
	if r := e.do("PUT", "/api/targets/2026-11/", f.headTok, body); r.Code != 200 {
		t.Fatalf("PUT: %d %s", r.Code, r.Body)
	}
	got := sub(e.do("GET", "/api/targets/2026-11/", f.managerTok, nil).JSON(t), "targets")
	if num(got, "waste_in_kg") != 3000000 || got["daily_rdf_lfw_kg"] != nil || got["efficiency_pct"] != 85.5 {
		t.Errorf("GET targets: %v", got)
	}

	// One day of November: a thirtieth of the monthly targets, one day of the daily ones.
	tg := sub(e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-10"), "targets")
	if num(tg, "waste_in_kg") != 100000 || num(tg, "rdf_produced_kg") != 50000 || num(tg, "rdf_delivered_kg") != 30000 ||
		num(tg, "operating_days") != 1 || num(tg, "daily_trips") != 200 || num(tg, "daily_rdf_msw_kg") != 500000 || tg["efficiency_pct"] != 85.5 {
		t.Errorf("one day: %v", tg)
	}
	// A whole month equals the monthly target.
	if tg := sub(e.dash(f.managerTok, "?date_from=2026-11-01&date_to=2026-11-30"), "targets"); num(tg, "waste_in_kg") != 3000000 || num(tg, "daily_trips") != 6000 {
		t.Errorf("full month: %v", tg)
	}
	// A month without a row has no target, and spanning into it makes the target unset.
	if tg := sub(e.dash(f.managerTok, "?date_from=2026-10-10&date_to=2026-10-10"), "targets"); tg["waste_in_kg"] != nil || tg["efficiency_pct"] != 90.0 {
		t.Errorf("month without targets: %v", tg)
	}
	if tg := sub(e.dash(f.managerTok, "?date_from=2026-11-20&date_to=2026-12-02"), "targets"); tg["waste_in_kg"] != nil {
		t.Errorf("range into an unset month: %v", tg)
	}

	// Saving again updates; clearing a field makes it "not set" again; both are audited.
	body["waste_in_kg"] = nil
	if r := e.do("PUT", "/api/targets/2026-11/", f.managerTok, body); r.Code != 200 {
		t.Fatalf("second PUT: %d %s", r.Code, r.Body)
	}
	if tg := sub(e.dash(f.managerTok, "?date_from=2026-11-10&date_to=2026-11-10"), "targets"); tg["waste_in_kg"] != nil {
		t.Errorf("cleared target must be null, got %v", tg["waste_in_kg"])
	}
	if e.auditCount(`entity='targets' AND entity_id='2026-11' AND action='create'`) != 1 || e.auditCount(`entity='targets' AND entity_id='2026-11' AND action='update'`) != 1 {
		t.Error("targets changes must be audited")
	}
}

func TestTargetsValidationAndRoles(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	for name, tok := range map[string]string{"admin": f.adminTok, "viewer": f.viewerTok} {
		if r := e.do("PUT", "/api/targets/2026-11/", tok, map[string]any{}); r.Code != 403 {
			t.Errorf("%s: %d", name, r.Code)
		}
	}
	bad := []map[string]any{
		{"waste_in_kg": -1}, {"operating_days": 32}, {"efficiency_pct": 101}, {"efficiency_pct": -1}, {"daily_trips": -5}, {"unknown_field": 1},
	}
	for _, b := range bad {
		if r := e.do("PUT", "/api/targets/2026-11/", f.managerTok, b); r.Code != 422 && r.Code != 400 {
			t.Errorf("%v: want rejection, got %d", b, r.Code)
		}
	}
	for _, m := range []string{"2026-13", "nov-2026", "2026-11-01"} {
		if r := e.do("PUT", "/api/targets/"+m+"/", f.managerTok, map[string]any{}); r.Code != 422 {
			t.Errorf("month %q: %d", m, r.Code)
		}
	}
	if e.auditCount(`entity='targets'`) != 0 {
		t.Error("rejected requests must leave no audit rows")
	}
}

// A saldo awal dated after today is refused: it would replace the live stock with a guess.
func TestOpeningBalanceCannotBeInTheFuture(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	lama := e.idByName("locations", "GUDANG LAMA")
	if r := e.putOpening(f.managerTok, lama, "2099-01-01", 1000, ""); r.Code != 422 {
		t.Fatalf("future opening balance: %d %s", r.Code, r.Body)
	}
	if r := e.putOpening(f.managerTok, lama, "2026-11-10", 1000, ""); r.Code != 200 && r.Code != 201 {
		t.Fatalf("opening balance in the past: %d %s", r.Code, r.Body)
	}
}
