package server_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"timbangan/internal/auth"
	"timbangan/internal/timeutil"
)

// ---- helpers ------------------------------------------------------------------------------------

type fixture struct {
	managerTok, headTok, adminTok, viewerTok string

	catFresh, catTPS, vehicle, regionWest, regionEast, originCeng, originCakung, locBunker int64
	outRDF, outResidue, locStorage, locOfftaker, line, driver                              int64
}

func (e *env) setup() fixture {
	e.t.Helper()
	var f fixture
	for role, dst := range map[string]*string{
		auth.RolePlantManager: &f.managerTok, auth.RolePlantHead: &f.headTok,
		auth.RoleWeighingAdmin: &f.adminTok, auth.RoleViewer: &f.viewerTok,
	} {
		e.seedUser("t_"+role, role, true)
		*dst = e.token("t_" + role)
	}
	f.catFresh, f.catTPS = e.idByName("receipt_categories", "Fresh Waste"), e.idByName("receipt_categories", "TPS 3R")
	f.vehicle = e.idByName("vehicle_types", "COMPACTOR BESAR")
	f.regionWest, f.regionEast = e.idByName("regions", "JAKARTA BARAT"), e.idByName("regions", "JAKARTA TIMUR")
	f.originCeng, f.originCakung = e.idByName("origins", "CENGKARENG"), e.idByName("origins", "CAKUNG")
	f.locBunker = e.idByName("locations", "BUNKER MSW")
	f.outRDF, f.outResidue = e.idByName("output_categories", "RDF MSW"), e.idByName("output_categories", "RESIDU HUMUSOIL")
	f.locStorage, f.locOfftaker = e.idByName("locations", "GUDANG BARU"), e.idByName("locations", "PT. INDOCEMENT TUNGGAL PRAKARSA")
	f.line, f.driver = e.idByName("production_lines", "LINE A"), e.idByName("drivers", "YAHYA")
	return f
}

// at builds an RFC 3339 time in Jakarta: at(10, 9, 30) is the 10th of November 2026, 09:30.
func at(day, h, m int) string {
	return time.Date(2026, 11, day, h, m, 0, 0, timeutil.Location).Format(time.RFC3339)
}

func (f fixture) receipt(day, h, m int) map[string]any {
	return map[string]any{
		"category_id": f.catFresh, "vehicle_type_id": f.vehicle, "plate_no": "B 9204 PJA", "door_no": "0845 B",
		"origin_id": f.originCeng, "time_in": at(day, h, m), "time_out": at(day, h, m+25),
		"weight_in_kg": 12480, "weight_out_kg": 5230, "note": "", "location_id": f.locBunker,
	}
}

func (f fixture) output(day, h, m int, loc int64) map[string]any {
	return map[string]any{
		"category_id": f.outRDF, "plate_no": "B 9047 KIU", "driver_id": f.driver, "location_id": loc, "line_id": f.line,
		"time_in": at(day, h, m), "time_out": at(day, h, m+30), "weight_in_kg": 13120, "weight_out_kg": 31000,
	}
}

func (e *env) mustCreate(path, tok string, body map[string]any) map[string]any {
	e.t.Helper()
	r := e.do("POST", path, tok, body)
	if r.Code != 201 {
		e.t.Fatalf("POST %s: %d %s", path, r.Code, r.Body)
	}
	return r.JSON(e.t)
}

func num(m map[string]any, key string) int { return int(m[key].(float64)) }

func clone(m map[string]any, with map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	for k, v := range with {
		out[k] = v
	}
	return out
}

func path(base string, id any) string { return fmt.Sprintf("%s%v", base, id) }

// ---- C-01, C-06, C-10: a receipt is derived by the server ---------------------------------------

func TestReceiptCreateDerivesEverything(t *testing.T) {
	e := newEnv(t)
	f := e.setup()

	body := clone(f.receipt(12, 14, 20), map[string]any{
		"time_out": at(12, 14, 48), "plate_no": "b 9565 por.", "door_no": "1075 u.", "region_id": nil,
		// A client may send derived values; the server must ignore them.
		"net_kg": 999999, "shift": 3, "duration_min": 1, "tx_date": "2020-01-01",
	})
	got := e.mustCreate("/api/receipts/", f.adminTok, body)

	if num(got, "net_kg") != 7250 || num(got, "duration_min") != 28 || num(got, "shift") != 1 || got["tx_date"] != "2026-11-12" {
		t.Errorf("derived values wrong: net=%v duration=%v shift=%v date=%v", got["net_kg"], got["duration_min"], got["shift"], got["tx_date"])
	}
	if got["plate_no"] != "B 9565 POR" || got["door_no"] != "1075 U" {
		t.Errorf("plate and door must be cleaned, got %q and %q", got["plate_no"], got["door_no"])
	}
	if got["region"] != "JAKARTA BARAT" || got["origin"] != "CENGKARENG" || got["category"] != "Fresh Waste" {
		t.Errorf("names must be resolved and the region derived from the origin: %v", got)
	}
	if got["created_by_name"] != "T_WEIGHING_ADMIN" || got["verification_status"] != "belum_diverifikasi" {
		t.Errorf("unexpected creator or status: %v", got)
	}

	if r := e.do("GET", path("/api/receipts/", got["id"]), f.adminTok, nil); r.Code != 200 || r.JSON(t)["plate_no"] != "B 9565 POR" {
		t.Errorf("GET: %d %s", r.Code, r.Body)
	}
	if e.auditCount(`action='create' AND entity='receipts' AND entity_id=$1`, fmt.Sprint(got["id"])) != 1 {
		t.Error("creation must be audited exactly once")
	}
}

// D-01..D-06 through the API, and C-12 (a truck crossing midnight).
func TestReceiptShiftBoundariesAndMidnight(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	cases := []struct {
		day, h, m, shift int
		date             string
	}{
		{11, 7, 59, 3, "2026-11-11"}, {11, 8, 0, 1, "2026-11-11"}, {11, 15, 59, 1, "2026-11-11"},
		{11, 16, 0, 2, "2026-11-11"}, {11, 23, 59, 2, "2026-11-11"}, {12, 0, 0, 3, "2026-11-12"},
	}
	for _, c := range cases {
		body := clone(f.receipt(c.day, c.h, c.m), map[string]any{"time_out": time.Date(2026, 11, c.day, c.h, c.m, 0, 0, timeutil.Location).Add(10 * time.Minute).Format(time.RFC3339)})
		got := e.mustCreate("/api/receipts/", f.managerTok, body)
		if num(got, "shift") != c.shift || got["tx_date"] != c.date {
			t.Errorf("%02d:%02d on the %dth: want shift %d on %s, got shift %v on %v", c.h, c.m, c.day, c.shift, c.date, got["shift"], got["tx_date"])
		}
	}

	// C-12: in 23:50, out 00:20 the next day: dated and shifted by the entry time.
	crossing := clone(f.receipt(11, 23, 50), map[string]any{"time_out": at(12, 0, 20)})
	got := e.mustCreate("/api/receipts/", f.managerTok, crossing)
	if got["tx_date"] != "2026-11-11" || num(got, "shift") != 2 || num(got, "duration_min") != 30 {
		t.Errorf("a truck crossing midnight belongs to the entry date and shift: %v", got)
	}
}

// C-04, C-05, C-07..C-09 and friends.
func TestReceiptValidation(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	base := f.receipt(12, 10, 0)

	if _, err := e.pool.Exec(context.Background(), `UPDATE receipt_categories SET is_active = false WHERE id = $1`, f.catTPS); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		with  map[string]any
		field string
	}{
		{"C-04 empty weight above loaded weight", map[string]any{"weight_in_kg": 5000, "weight_out_kg": 9000}, "weight_out_kg"},
		{"C-05 exit before entry", map[string]any{"time_out": at(12, 9, 0)}, "time_out"},
		{"entry in the future", map[string]any{"time_in": at(13, 9, 0), "time_out": at(13, 9, 30)}, "time_in"},
		{"C-07 note of 256 characters", map[string]any{"note": strings.Repeat("a", 256)}, "note"},
		{"C-08 unknown category", map[string]any{"category_id": 999999}, "category_id"},
		{"C-08 deactivated category", map[string]any{"category_id": f.catTPS}, "category_id"},
		{"missing category", map[string]any{"category_id": 0}, "category_id"},
		{"unknown vehicle type", map[string]any{"vehicle_type_id": 999999}, "vehicle_type_id"},
		{"C-09 origin from another region", map[string]any{"region_id": f.regionEast}, "origin_id"},
		{"empty plate", map[string]any{"plate_no": " . "}, "plate_no"},
		{"typo weight (extra digit)", map[string]any{"weight_in_kg": 1248000}, "weight_in_kg"},
	}
	for _, c := range cases {
		r := e.do("POST", "/api/receipts/", f.managerTok, clone(base, c.with))
		if r.Code != 422 || r.JSON(t)["field"] != c.field {
			t.Errorf("%s: want 422 on %s, got %d %s", c.name, c.field, r.Code, r.Body)
		}
	}
	if r := e.do("POST", "/api/receipts/", f.managerTok, clone(base, map[string]any{"colour": "red"})); r.Code != 400 {
		t.Errorf("unknown field: want 400, got %d", r.Code)
	}
	if n := e.scalar("SELECT count(*) FROM receipts").(int64); n != 0 {
		t.Errorf("rejected input must not leave rows behind, found %d", n)
	}
	if n := e.auditCount(`entity='receipts'`); n != 0 {
		t.Errorf("rejected input must not leave audit rows behind, found %d", n)
	}
	// A matching origin and region is fine, and exactly 255 characters of note is accepted.
	ok := clone(base, map[string]any{"region_id": f.regionWest, "note": strings.Repeat("a", 255)})
	if r := e.do("POST", "/api/receipts/", f.managerTok, ok); r.Code != 201 {
		t.Errorf("valid input rejected: %d %s", r.Code, r.Body)
	}
}

// C-02, C-03: production and delivery entries and their kind.
func TestOutputsProductionAndDelivery(t *testing.T) {
	e := newEnv(t)
	f := e.setup()

	prod := e.mustCreate("/api/outputs/", f.adminTok, f.output(12, 9, 0, f.locStorage))
	if prod["kind"] != "production" || num(prod, "net_kg") != 17880 || prod["location"] != "GUDANG BARU" || prod["flow"] != "production" {
		t.Errorf("production entry wrong: %v", prod)
	}
	del := e.mustCreate("/api/outputs/", f.adminTok, clone(f.output(12, 10, 0, f.locOfftaker), map[string]any{
		"receipt_no": " 101509 ", "shipper_name": "  PT.  INDOCEMENT  TUNGGAL PRAKARSA ", "weight_in_kg": 31000, "weight_out_kg": 13120,
	}))
	if del["kind"] != "delivery" || num(del, "net_kg") != 17880 || del["receipt_no"] != "101509" || del["shipper_name"] != "PT. INDOCEMENT TUNGGAL PRAKARSA" {
		t.Errorf("delivery entry wrong: %v", del)
	}

	var lists = map[string]int{"production": 1, "delivery": 1, "": 2}
	for kind, want := range lists {
		r := e.do("GET", "/api/outputs/?kind="+kind, f.managerTok, nil)
		if r.Code != 200 || num(r.JSON(t), "total") != want {
			t.Errorf("list kind=%q: want %d, got %d %s", kind, want, r.Code, r.Body)
		}
	}
	if r := e.do("GET", "/api/outputs/?kind=other", f.managerTok, nil); r.Code != 422 {
		t.Errorf("unknown kind: want 422, got %d", r.Code)
	}

	for _, c := range []struct {
		name  string
		with  map[string]any
		field string
	}{
		{"location is required", map[string]any{"location_id": 0}, "location_id"},
		{"unknown location", map[string]any{"location_id": 999999}, "location_id"},
		{"unknown driver", map[string]any{"driver_id": 999999}, "driver_id"},
		{"unknown line", map[string]any{"line_id": 999999}, "line_id"},
		{"receipt number too long", map[string]any{"receipt_no": strings.Repeat("9", 51)}, "receipt_no"},
		{"exit before entry", map[string]any{"time_out": at(12, 8, 0)}, "time_out"},
	} {
		r := e.do("POST", "/api/outputs/", f.managerTok, clone(f.output(12, 9, 0, f.locStorage), c.with))
		if r.Code != 422 || r.JSON(t)["field"] != c.field {
			t.Errorf("%s: want 422 on %s, got %d %s", c.name, c.field, r.Code, r.Body)
		}
	}
	if e.auditCount(`action='create' AND entity='outputs'`) != 2 {
		t.Error("each saved output must be audited once, rejected ones not at all")
	}
}

// ---- A-05/A-06 style access control -------------------------------------------------------------

func TestTransactionAccessByRole(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	r1 := e.mustCreate("/api/receipts/", f.managerTok, f.receipt(12, 10, 0))
	o1 := e.mustCreate("/api/outputs/", f.managerTok, f.output(12, 10, 0, f.locStorage))
	rp, op := path("/api/receipts/", r1["id"]), path("/api/outputs/", o1["id"])

	calls := []struct{ method, url string }{
		{"GET", "/api/receipts/"}, {"POST", "/api/receipts/"}, {"GET", rp}, {"PUT", rp}, {"DELETE", rp}, {"PATCH", rp + "/verification"},
		{"GET", "/api/outputs/"}, {"POST", "/api/outputs/"}, {"GET", op}, {"PUT", op}, {"DELETE", op}, {"PATCH", op + "/verification"},
		{"GET", "/api/weighings/"},
	}
	for _, c := range calls {
		if got := e.do(c.method, c.url, f.viewerTok, map[string]any{"status": "benar"}); got.Code != 403 {
			t.Errorf("Pelihat %s %s: want 403, got %d", c.method, c.url, got.Code)
		}
		if got := e.do(c.method, c.url, "", nil); got.Code != 401 {
			t.Errorf("no login %s %s: want 401, got %d", c.method, c.url, got.Code)
		}
	}

	// Verification belongs to the supervisors.
	if r := e.do("PATCH", rp+"/verification", f.adminTok, map[string]any{"status": "benar"}); r.Code != 403 {
		t.Errorf("Admin Timbangan must not verify: got %d", r.Code)
	}
	for _, tok := range []string{f.headTok, f.managerTok} {
		if r := e.do("PATCH", rp+"/verification", tok, map[string]any{"status": "benar"}); r.Code != 200 {
			t.Errorf("supervisor verify receipt: %d %s", r.Code, r.Body)
		}
	}
	if r := e.do("PATCH", op+"/verification", f.headTok, map[string]any{"status": "beda"}); r.Code != 200 {
		t.Errorf("verify output: %d %s", r.Code, r.Body)
	}
	if r := e.do("PATCH", rp+"/verification", f.headTok, map[string]any{"status": "mungkin"}); r.Code != 422 {
		t.Errorf("unknown status: want 422, got %d", r.Code)
	}
	if got := e.do("GET", rp, f.adminTok, nil).JSON(t)["verification_status"]; got != "benar" {
		t.Errorf("status not stored: %v", got)
	}
	// C-11: audited with old and new value.
	if e.auditCount(`action='update' AND entity='receipts' AND old_values->>'verification_status'='belum_diverifikasi' AND new_values->>'verification_status'='benar'`) != 1 {
		t.Error("verification change must be audited")
	}
	// Changing it does not touch other columns.
	if after := e.do("GET", rp, f.adminTok, nil).JSON(t); num(after, "net_kg") != 7250 || after["plate_no"] != "B 9204 PJA" {
		t.Errorf("verification must not alter the transaction: %v", after)
	}

	// Editing the data of a verified transaction sends it back to "belum_diverifikasi" (audited);
	// saving it unchanged does not.
	if r := e.do("PUT", rp, f.managerTok, f.receipt(12, 10, 0)); r.Code != 200 {
		t.Fatalf("unchanged save: %d %s", r.Code, r.Body)
	}
	if got := e.do("GET", rp, f.adminTok, nil).JSON(t)["verification_status"]; got != "benar" {
		t.Errorf("an unchanged save must keep the verification, got %v", got)
	}
	edited := f.receipt(12, 10, 0)
	edited["weight_in_kg"] = 13000
	if r := e.do("PUT", rp, f.managerTok, edited); r.Code != 200 || r.JSON(t)["verification_status"] != "belum_diverifikasi" {
		t.Fatalf("edit of a verified receipt: %d %s", r.Code, r.Body)
	}
	if e.auditCount(`action='update' AND entity='receipts' AND old_values->>'verification_status'='benar' AND new_values->>'verification_status'='belum_diverifikasi'`) != 1 {
		t.Error("the verification reset must be in the audit diff")
	}
}

// ---- E-01..E-05, E-11: the edit window, every role against the age of the transaction ------------

func TestEditWindowByRoleAndAge(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	toks := map[string]string{auth.RolePlantManager: f.managerTok, auth.RolePlantHead: f.headTok, auth.RoleWeighingAdmin: f.adminTok}

	type result struct {
		code         int
		needsRequest bool
	}
	allowed, request := result{200, false}, result{403, true}
	cases := []struct {
		role string
		age  int // days between the transaction date H and the day of the edit
		want result
	}{
		{auth.RoleWeighingAdmin, 0, allowed},
		{auth.RoleWeighingAdmin, 1, request},
		{auth.RoleWeighingAdmin, 5, request},
		{auth.RolePlantHead, 0, allowed},
		{auth.RolePlantHead, 1, allowed},
		{auth.RolePlantHead, 2, request},
		{auth.RolePlantHead, 30, request},
		{auth.RolePlantManager, 0, allowed},
		{auth.RolePlantManager, 2, allowed},
		{auth.RolePlantManager, 30, allowed},
	}
	for _, c := range cases {
		// The transaction is dated the 1st (H); it is entered on that day by the manager.
		e.now = time.Date(2026, 11, 1, 12, 0, 0, 0, timeutil.Location)
		rec := e.mustCreate("/api/receipts/", f.managerTok, f.receipt(1, 9, 0))
		out := e.mustCreate("/api/outputs/", f.managerTok, f.output(1, 9, 0, f.locStorage))
		e.now = time.Date(2026, 11, 1+c.age, 12, 0, 0, 0, timeutil.Location)

		check := func(label string, r resp) {
			t.Helper()
			needs, _ := r.JSON(t)["needs_request"].(bool)
			if r.Code != c.want.code || needs != c.want.needsRequest {
				t.Errorf("%s as %s at H+%d: want %d (needs_request=%v), got %d %s", label, c.role, c.age, c.want.code, c.want.needsRequest, r.Code, r.Body)
			}
		}
		check("PUT receipt", e.do("PUT", path("/api/receipts/", rec["id"]), toks[c.role], clone(f.receipt(1, 9, 0), map[string]any{"note": "diubah"})))
		check("PUT output", e.do("PUT", path("/api/outputs/", out["id"]), toks[c.role], clone(f.output(1, 9, 0, f.locStorage), map[string]any{"note": "diubah"})))

		wantNote := ""
		if c.want == allowed {
			wantNote = "diubah"
		}
		if got := e.do("GET", path("/api/receipts/", rec["id"]), f.managerTok, nil).JSON(t)["note"]; got != wantNote {
			t.Errorf("%s at H+%d: a refused edit must leave the data unchanged (note=%q, want %q)", c.role, c.age, got, wantNote)
		}

		check("DELETE receipt", e.do("DELETE", path("/api/receipts/", rec["id"]), toks[c.role], nil))
		check("DELETE output", e.do("DELETE", path("/api/outputs/", out["id"]), toks[c.role], nil))
		wantRows := int64(1)
		if c.want == allowed {
			wantRows = 0
		}
		if n := e.scalar("SELECT count(*) FROM receipts WHERE id = $1", rec["id"]).(int64); n != wantRows {
			t.Errorf("%s at H+%d: delete should leave %d rows, found %d", c.role, c.age, wantRows, n)
		}
	}
}

// E-11 and F-01: allowed edits and deletes are audited with old and new values.
func TestEditAndDeleteAreAudited(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rec := e.mustCreate("/api/receipts/", f.adminTok, f.receipt(12, 10, 0))
	id := fmt.Sprint(rec["id"])

	e.do("PUT", path("/api/receipts/", id), f.adminTok, clone(f.receipt(12, 10, 0), map[string]any{
		"plate_no": "B 1111 XYZ", "weight_out_kg": 5000, "category_id": f.catTPS,
	}))
	if e.auditCount(`action='update' AND entity='receipts' AND entity_id=$1
		AND old_values->>'plate_no'='B 9204 PJA' AND new_values->>'plate_no'='B 1111 XYZ'
		AND (new_values->>'net_kg')::int = 7480 AND old_values->>'category'='Fresh Waste' AND new_values->>'category'='TPS 3R'
		AND NOT new_values ? 'door_no'`, id) != 1 {
		t.Error("the update audit row must hold old and new values of exactly the changed fields (including derived net_kg)")
	}

	e.do("DELETE", path("/api/receipts/", id), f.adminTok, nil)
	if e.auditCount(`action='delete' AND entity='receipts' AND entity_id=$1 AND old_values->>'plate_no'='B 1111 XYZ'`, id) != 1 {
		t.Error("the delete audit row must keep the deleted values")
	}
	if r := e.do("GET", path("/api/receipts/", id), f.adminTok, nil); r.Code != 404 {
		t.Errorf("deleted receipt: want 404, got %d", r.Code)
	}
	if r := e.do("DELETE", "/api/receipts/999999", f.adminTok, nil); r.Code != 404 {
		t.Errorf("deleting an unknown id: want 404, got %d", r.Code)
	}
}

// Moving a transaction to another date must be allowed on the new date as well.
func TestEditCannotMoveRowOutsideTheWindow(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rec := e.mustCreate("/api/receipts/", f.adminTok, f.receipt(12, 10, 0)) // today (the 12th)

	older := clone(f.receipt(8, 10, 0), nil) // would become the 8th
	if r := e.do("PUT", path("/api/receipts/", rec["id"]), f.adminTok, older); r.Code != 403 {
		t.Errorf("Anggota moving a row to a date outside the window: want 403, got %d %s", r.Code, r.Body)
	}
	if got := e.do("GET", path("/api/receipts/", rec["id"]), f.managerTok, nil).JSON(t)["tx_date"]; got != "2026-11-12" {
		t.Errorf("the row must not have moved, tx_date=%v", got)
	}
	if r := e.do("PUT", path("/api/receipts/", rec["id"]), f.managerTok, older); r.Code != 200 {
		t.Errorf("Pengawas may move it: %d %s", r.Code, r.Body)
	}
}

// Back-dating when creating: Anggota one day, SPV and Pengawas freely (open question Q15).
func TestCreateBackdating(t *testing.T) {
	e := newEnv(t) // now = 12 Nov, 18:00
	f := e.setup()
	if r := e.do("POST", "/api/receipts/", f.adminTok, f.receipt(11, 9, 0)); r.Code != 201 {
		t.Errorf("Anggota entering yesterday's truck: want 201, got %d %s", r.Code, r.Body)
	}
	r := e.do("POST", "/api/receipts/", f.adminTok, f.receipt(10, 9, 0))
	// There is no row yet to file a request against, so the answer must not offer one.
	if r.Code != 403 || r.JSON(t)["needs_request"] == true {
		t.Errorf("Anggota entering two days back: want a plain 403, got %d %s", r.Code, r.Body)
	}
	for name, tok := range map[string]string{"SPV": f.headTok, "Pengawas": f.managerTok} {
		if r := e.do("POST", "/api/receipts/", tok, f.receipt(2, 9, 0)); r.Code != 201 {
			t.Errorf("%s back-dating: want 201, got %d %s", name, r.Code, r.Body)
		}
	}
}

// C-08: an unchanged reference to a since-deactivated master row stays valid when editing old data.
func TestEditKeepsReferenceToDeactivatedMaster(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rec := e.mustCreate("/api/receipts/", f.adminTok, f.receipt(12, 10, 0))
	if _, err := e.pool.Exec(context.Background(), `UPDATE receipt_categories SET is_active = false WHERE id = $1`, f.catFresh); err != nil {
		t.Fatal(err)
	}
	if r := e.do("PUT", path("/api/receipts/", rec["id"]), f.adminTok, clone(f.receipt(12, 10, 0), map[string]any{"note": "koreksi"})); r.Code != 200 {
		t.Errorf("editing a row whose category was deactivated later: %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/receipts/", f.adminTok, f.receipt(12, 11, 0)); r.Code != 422 {
		t.Errorf("a NEW entry with the deactivated category must be refused, got %d", r.Code)
	}
}

// ---- lists --------------------------------------------------------------------------------------

func TestReceiptListFiltersPagingAndSummary(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	mk := func(day, h int, with map[string]any) map[string]any {
		return e.mustCreate("/api/receipts/", f.managerTok, clone(f.receipt(day, h, 0), with))
	}
	// net = in - out
	mk(10, 9, map[string]any{"weight_in_kg": 10000, "weight_out_kg": 4000, "plate_no": "B 1001 AAA"})                              // 6000, shift 1, day 10
	mk(10, 17, map[string]any{"weight_in_kg": 11000, "weight_out_kg": 4000, "plate_no": "B 1002 BBB", "category_id": f.catTPS})    // 7000, shift 2
	mk(11, 3, map[string]any{"weight_in_kg": 12000, "weight_out_kg": 4000, "plate_no": "B 1003 CCC", "origin_id": f.originCakung}) // 8000, shift 3, east
	mk(11, 9, map[string]any{"weight_in_kg": 13000, "weight_out_kg": 4000, "plate_no": "D 2004 DDD"})                              // 9000
	mk(12, 9, map[string]any{"weight_in_kg": 14000, "weight_out_kg": 4000, "plate_no": "B 1005 EEE", "door_no": "0777 X"})         // 10000

	total := func(query string) (int, int) {
		r := e.do("GET", "/api/receipts/"+query, f.adminTok, nil)
		if r.Code != 200 {
			t.Fatalf("list %q: %d %s", query, r.Code, r.Body)
		}
		j := r.JSON(t)
		s := j["summary"].(map[string]any)
		return num(j, "total"), num(s, "net_kg")
	}
	checks := []struct {
		query string
		count int
		netKg int
	}{
		{"", 5, 40000},
		{"?date_from=2026-11-11", 3, 27000},
		{"?date_to=2026-11-10", 2, 13000},
		{"?date_from=2026-11-10&date_to=2026-11-10", 2, 13000},
		{"?shift=1", 3, 25000}, // 9:00 on three days (10, 11, 12)
		{"?shift=3", 1, 8000},
		{fmt.Sprintf("?category_id=%d", f.catTPS), 1, 7000},
		{fmt.Sprintf("?region_id=%d", f.regionEast), 1, 8000},
		{fmt.Sprintf("?origin_id=%d", f.originCakung), 1, 8000},
		{"?q=1003", 1, 8000},
		{"?q=b%201", 3, 23000}, // plates starting "B 1" (1001, 1002, 1005... and 1003) - see below
		{"?q=0777", 1, 10000},  // door number search
		{"?status=belum_diverifikasi", 5, 40000},
		{"?status=benar", 0, 0},
	}
	// "?q=b 1" matches B 1001, B 1002, B 1003, B 1005 = 6000+7000+8000+10000
	checks[10].count, checks[10].netKg = 4, 31000
	for _, c := range checks {
		if n, kg := total(c.query); n != c.count || kg != c.netKg {
			t.Errorf("%q: want %d rows / %d kg, got %d / %d", c.query, c.count, c.netKg, n, kg)
		}
	}

	// Pagination: newest first, the summary covers the whole filtered set, not the page.
	r := e.do("GET", "/api/receipts/?page_size=2&page=1", f.adminTok, nil).JSON(t)
	items := r["items"].([]any)
	if len(items) != 2 || num(r, "total") != 5 || num(r["summary"].(map[string]any), "net_kg") != 40000 {
		t.Errorf("page 1: %v", r)
	}
	if items[0].(map[string]any)["plate_no"] != "B 1005 EEE" {
		t.Errorf("newest first: got %v", items[0].(map[string]any)["plate_no"])
	}
	last := e.do("GET", "/api/receipts/?page_size=2&page=3", f.adminTok, nil).JSON(t)["items"].([]any)
	if len(last) != 1 {
		t.Errorf("page 3 of 5 rows at size 2 holds 1 row, got %d", len(last))
	}
	if r := e.do("GET", "/api/receipts/?page_size=100000", f.adminTok, nil).JSON(t); num(r, "page_size") != 200 {
		t.Errorf("page size must be capped at 200, got %v", r["page_size"])
	}

	for _, bad := range []string{"?date_from=12-11-2026", "?shift=abc", "?status=maybe", "?region_id=x"} {
		if r := e.do("GET", "/api/receipts/"+bad, f.adminTok, nil); r.Code != 422 {
			t.Errorf("%s: want 422, got %d", bad, r.Code)
		}
	}
	// The search term is not a SQL pattern: % and _ are literal.
	if n, _ := total("?q=%25"); n != 0 {
		t.Errorf("a literal %% must not match everything, got %d", n)
	}
}

func TestWeighingsCombinedList(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.mustCreate("/api/receipts/", f.managerTok, f.receipt(12, 9, 0))               // net 7250
	e.mustCreate("/api/outputs/", f.managerTok, f.output(12, 10, 0, f.locStorage))  // net 17880 production
	e.mustCreate("/api/outputs/", f.managerTok, f.output(12, 11, 0, f.locOfftaker)) // net 17880 delivery
	e.mustCreate("/api/receipts/", f.managerTok, clone(f.receipt(11, 9, 0), map[string]any{"plate_no": "L 1 A"}))

	get := func(q string) map[string]any {
		r := e.do("GET", "/api/weighings/"+q, f.adminTok, nil)
		if r.Code != 200 {
			t.Fatalf("%q: %d %s", q, r.Code, r.Body)
		}
		return r.JSON(t)
	}
	all := get("")
	if num(all, "total") != 4 || num(all["summary"].(map[string]any), "net_kg") != 7250+17880+17880+7250 {
		t.Errorf("combined totals wrong: %v", all)
	}
	items := all["items"].([]any)
	first := items[0].(map[string]any)
	if first["kind"] != "delivery" || first["place"] != "PT. INDOCEMENT TUNGGAL PRAKARSA" {
		t.Errorf("newest first, with the destination as place: %v", first)
	}
	for kind, want := range map[string]int{"receipt": 2, "production": 1, "delivery": 1} {
		if n := num(get("?kind="+kind), "total"); n != want {
			t.Errorf("kind=%s: want %d, got %d", kind, want, n)
		}
	}
	if n := num(get("?date_from=2026-11-12&shift=1"), "total"); n != 3 {
		t.Errorf("date+shift filter: want 3, got %d", n)
	}
	if n := num(get("?q=l%201"), "total"); n != 1 {
		t.Errorf("plate search: want 1, got %d", n)
	}
	if r := e.do("GET", "/api/weighings/?kind=x", f.adminTok, nil); r.Code != 422 {
		t.Errorf("unknown kind: want 422, got %d", r.Code)
	}
}

// ---- sorting of the transaction lists --------------------------------------------------------------

func TestListSortByTimeShiftAndCategory(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f) // 10 Nov: Fresh 09:00 (S1), Fresh 17:00 (S2), TPS 3R 10:00 (S1); 11 Nov: Fresh 01:00 (S3)

	col := func(url, key string) []string {
		r := e.get(url, f.managerTok)
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", url, r.Code, r.Body)
		}
		var out []string
		for _, it := range r.JSON(t)["items"].([]any) {
			out = append(out, fmt.Sprint(it.(map[string]any)[key]))
		}
		return out
	}
	join := func(v []string) string { return strings.Join(v, ",") }

	// Default stays newest first.
	if got := join(col("/api/receipts/", "shift")); got != "3,2,1,1" {
		t.Errorf("default order: shift %s", got)
	}
	if got := join(col("/api/receipts/?sort=shift&dir=asc", "shift")); got != "1,1,2,3" {
		t.Errorf("shift asc: %s", got)
	}
	if got := join(col("/api/receipts/?sort=shift&dir=desc", "shift")); got != "3,2,1,1" {
		t.Errorf("shift desc: %s", got)
	}
	// Category by name; the entry time (newest first) breaks ties.
	if got := join(col("/api/receipts/?sort=category&dir=asc", "category")); got != "Fresh Waste,Fresh Waste,Fresh Waste,TPS 3R" {
		t.Errorf("category asc: %s", got)
	}
	if got := join(col("/api/receipts/?sort=category&dir=desc", "category")); got != "TPS 3R,Fresh Waste,Fresh Waste,Fresh Waste" {
		t.Errorf("category desc: %s", got)
	}
	asc := col("/api/receipts/?sort=time_in&dir=asc", "tx_date")
	if asc[0] != "2026-11-10" || asc[len(asc)-1] != "2026-11-11" {
		t.Errorf("time asc: %v", asc)
	}
	// Outputs and the combined Timbangan list accept the same keys.
	if got := col("/api/outputs/?sort=shift&dir=asc", "shift"); got[0] != "1" || got[len(got)-1] < got[0] {
		t.Errorf("outputs shift asc: %v", got)
	}
	if r := e.get("/api/weighings/?sort=category&dir=desc", f.managerTok); r.Code != 200 {
		t.Errorf("weighings category desc: %d %s", r.Code, r.Body)
	}
	// Anything else is refused instead of reaching the SQL text.
	for _, bad := range []string{"sort=plate_no", "sort=id%3Bdrop", "sort=shift&dir=sideways"} {
		for _, p := range []string{"/api/receipts/", "/api/outputs/", "/api/weighings/"} {
			if r := e.get(p+"?"+bad, f.managerTok); r.Code != 422 {
				t.Errorf("%s?%s: want 422, got %d", p, bad, r.Code)
			}
		}
	}
}
