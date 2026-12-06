package server_test

import (
	"bytes"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

// ---- helpers -------------------------------------------------------------------------------------

// sheetRows reads the first sheet of an .xlsx response with raw cell values: dates and times come
// back as Excel serial numbers, proving they are real dates and not text.
func sheetRows(t *testing.T, body []byte) [][]string {
	t.Helper()
	f, err := excelize.OpenReader(bytes.NewReader(body))
	if err != nil {
		t.Fatalf("not an xlsx file: %v (%.80s)", err, body)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetName(0), excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// serial is the Excel serial number of a wall-clock moment in November 2026.
func serial(day, h, m int) float64 {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	d := time.Date(2026, 11, day, h, m, 0, 0, time.UTC)
	return d.Sub(base).Hours() / 24
}

func closeTo(s string, want float64) bool {
	got, err := strconv.ParseFloat(s, 64)
	return err == nil && math.Abs(got-want) < 1e-6
}

func colIndex(t *testing.T, header []string, name string) int {
	t.Helper()
	for i, h := range header {
		if h == name {
			return i
		}
	}
	t.Fatalf("column %q not in %v", name, header)
	return -1
}

func (e *env) get(path, tok string) resp { return e.do("GET", path, tok, nil) }

// ---- F-03, F-04, F-05, F-07: the audit log page ----------------------------------------------------

func TestAuditLogFiltersAndAccess(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.mustCreate("/api/receipts/", f.managerTok, f.receipt(10, 9, 0))
	if r := e.do("PUT", path("/api/receipts/", rc["id"]), f.managerTok, clone(f.receipt(10, 9, 0), map[string]any{"plate_no": "B 7777 ZZ"})); r.Code != 200 {
		t.Fatalf("update: %d %s", r.Code, r.Body)
	}
	e.login("ghost", "salah") // a failed login is written too

	list := func(query string, tok string) map[string]any {
		t.Helper()
		r := e.get("/api/audit-logs/"+query, tok)
		if r.Code != 200 {
			t.Fatalf("GET audit-logs%s: %d %s", query, r.Code, r.Body)
		}
		return r.JSON(t)
	}
	items := func(m map[string]any) []map[string]any {
		var out []map[string]any
		for _, it := range m["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		return out
	}

	// Entity + action pick exactly the update, with the changed column only (F-05).
	m := list("?entity=receipts&action=update", f.headTok)
	got := items(m)
	if num(m, "total") != 1 || len(got) != 1 || got[0]["entity_id"] != fmt.Sprint(rc["id"]) {
		t.Fatalf("update of the receipt: %v", m)
	}
	oldV, newV := got[0]["old_values"].(map[string]any), got[0]["new_values"].(map[string]any)
	if oldV["plate_no"] != "B 9204 PJA" || newV["plate_no"] != "B 7777 ZZ" || got[0]["username"] != "t_plant_manager" {
		t.Errorf("diff or actor wrong: %v", got[0])
	}
	if len(newV) != 1 {
		t.Errorf("only changed columns are stored, got %v", newV)
	}

	// Search by id text, filter by user.
	if m := list("?q=ghost", f.managerTok); num(m, "total") != 1 || items(m)[0]["action"] != "login" || items(m)[0]["username"] != nil {
		t.Errorf("search by id: %v", m)
	}
	var managerID int
	if err := e.pool.QueryRow(e.ctx(), "SELECT id FROM users WHERE username = 't_plant_manager'").Scan(&managerID); err != nil {
		t.Fatal(err)
	}
	m = list("?user_id="+strconv.Itoa(managerID), f.managerTok)
	for _, it := range items(m) {
		if num(it, "user_id") != managerID {
			t.Errorf("user filter leaked %v", it)
		}
	}

	// Date filter (calendar dates in Jakarta): 17:30 UTC on the 10th is 00:30 on the 11th in Jakarta.
	if _, err := e.pool.Exec(e.ctx(), `INSERT INTO audit_logs (occurred_at, action, entity, entity_id) VALUES
		('2026-11-10 17:30:00+00', 'update', 'zona_waktu', 'tengah-malam'), ('2026-11-10 16:30:00+00', 'update', 'zona_waktu', 'jam-23')`); err != nil {
		t.Fatal(err)
	}
	day := func(d string) []string {
		var ids []string
		for _, it := range items(list("?entity=zona_waktu&date_from="+d+"&date_to="+d, f.managerTok)) {
			ids = append(ids, it["entity_id"].(string))
		}
		return ids
	}
	if got := day("2026-11-11"); len(got) != 1 || got[0] != "tengah-malam" {
		t.Errorf("11 Nov in Jakarta: %v", got)
	}
	if got := day("2026-11-10"); len(got) != 1 || got[0] != "jam-23" {
		t.Errorf("10 Nov in Jakarta: %v", got)
	}
	if m := list("?date_to=2000-01-01", f.managerTok); num(m, "total") != 0 {
		t.Errorf("nothing before 2000: %v", m["total"])
	}
	all := list("?date_from=2000-01-01&date_to=2099-12-31", f.managerTok)

	// Newest first, with pagination.
	p := list("?page_size=2&page=1", f.managerTok)
	pi := items(p)
	if len(pi) != 2 || num(p, "total") != num(all, "total") || num(pi[0], "id") <= num(pi[1], "id") {
		t.Errorf("pagination/order: %v", p)
	}

	// Options for the filter dropdowns.
	opt := e.get("/api/audit-logs/options", f.headTok)
	if opt.Code != 200 || !strings.Contains(string(opt.Body), `"receipts"`) || !strings.Contains(string(opt.Body), "t_plant_manager") {
		t.Errorf("options: %d %s", opt.Code, opt.Body)
	}

	// Validation.
	for _, q := range []string{"?action=hack", "?date_from=kemarin", "?user_id=abc"} {
		if r := e.get("/api/audit-logs/"+q, f.managerTok); r.Code != 422 {
			t.Errorf("%s: want 422, got %d", q, r.Code)
		}
	}

	// F-07: only the two supervisor roles.
	for name, tok := range map[string]string{"admin timbangan": f.adminTok, "pelihat": f.viewerTok} {
		if r := e.get("/api/audit-logs/", tok); r.Code != 403 {
			t.Errorf("%s: want 403, got %d", name, r.Code)
		}
		if r := e.get("/api/audit-logs/export", tok); r.Code != 403 {
			t.Errorf("%s export: want 403, got %d", name, r.Code)
		}
	}
	if r := e.get("/api/audit-logs/", ""); r.Code != 401 {
		t.Errorf("anonymous: want 401, got %d", r.Code)
	}

	// F-03: there is no way to change the log through the API.
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		for _, p := range []string{"/api/audit-logs/", "/api/audit-logs/1"} {
			if r := e.do(method, p, f.managerTok, map[string]any{"action": "create"}); r.Code < 400 {
				t.Errorf("%s %s must not succeed, got %d", method, p, r.Code)
			}
		}
	}
}

// The trail of the edit-permission flow (M6) can be found in the page by entity and by action.
func TestAuditLogShowsApprovalTrail(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	rc := e.receiptOn(f, 10)
	req := e.request(f.adminTok, "receipt", rc["id"], "edit", "salah plat")
	id := req.JSON(t)["id"]
	e.decide(f.headTok, id, "approve", "ok")
	if r := e.decide(f.managerTok, id, "reject", "bukan sekarang"); r.Code != 200 {
		t.Fatalf("reject: %d %s", r.Code, r.Body)
	}

	r := e.get("/api/audit-logs/?entity=edit_requests", f.headTok)
	var actions []string
	for _, it := range r.JSON(t)["items"].([]any) {
		actions = append(actions, it.(map[string]any)["action"].(string))
	}
	// newest first: reject (Pengawas), approve (SPV), create (Anggota)
	if strings.Join(actions, ",") != "reject,approve,create" {
		t.Errorf("edit_requests trail: %v", actions)
	}
	for _, a := range []string{"approve", "reject"} {
		if m := e.get("/api/audit-logs/?action="+a, f.headTok).JSON(t); num(m, "total") != 1 {
			t.Errorf("action filter %s: %v", a, m["total"])
		}
	}
}

// F-08, J-06: an export of the log is itself in the log, with the filters used.
func TestAuditLogExport(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.mustCreate("/api/receipts/", f.managerTok, f.receipt(10, 9, 0))
	e.mustCreate("/api/receipts/", f.managerTok, f.receipt(10, 10, 0))

	r := e.get("/api/audit-logs/export?entity=receipts&action=create", f.headTok)
	if r.Code != 200 {
		t.Fatalf("export: %d %s", r.Code, r.Body)
	}
	rows := sheetRows(t, r.Body)
	if len(rows) != 3 || rows[0][0] != "Waktu" || rows[1][4] != "receipts" || rows[1][3] != "create" {
		t.Errorf("audit export rows: %v", rows)
	}
	if !closeToWithin(rows[1][0], time.Now()) {
		t.Errorf("time must be a real Excel date-time near now, got %q", rows[1][0])
	}
	if n := e.auditCount(`action='export' AND entity='audit_logs' AND new_values->'filters'->>'entity' = 'receipts' AND (new_values->>'rows')::int = 2`); n != 1 {
		t.Errorf("the export must be audited with filters and row count, got %d", n)
	}
}

// closeToWithin: an Excel serial (Jakarta wall clock) within two days of the given moment.
func closeToWithin(s string, now time.Time) bool {
	got, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return false
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	return math.Abs(now.UTC().Sub(base).Hours()/24-got) < 2
}

// ---- J-01, J-02, J-05, J-06: exports of the transaction lists --------------------------------------

func TestReceiptAndOutputExports(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)

	r := e.get("/api/receipts/export?date_from=2026-11-10&date_to=2026-11-10", f.adminTok) // Anggota may export
	if r.Code != 200 {
		t.Fatalf("export: %d", r.Code)
	}
	rows := sheetRows(t, r.Body)
	if len(rows) != 4 { // header + 3 receipts on 10 Nov
		t.Fatalf("want header + 3 rows, got %d: %v", len(rows), rows)
	}
	h := rows[0]
	// Oldest first: Fresh Waste 09:00, TPS 3R 10:00, Fresh Waste 17:00.
	first := rows[1]
	if first[colIndex(t, h, "Kategori")] != "Fresh Waste" || first[colIndex(t, h, "Plat")] != "B 9204 PJA" {
		t.Errorf("first row: %v", first)
	}
	if !closeTo(first[colIndex(t, h, "Tanggal")], serial(10, 0, 0)) {
		t.Errorf("Tanggal must be an Excel date serial %v, got %q", serial(10, 0, 0), first[colIndex(t, h, "Tanggal")])
	}
	if !closeTo(first[colIndex(t, h, "Jam Masuk")], serial(10, 9, 0)) || !closeTo(first[colIndex(t, h, "Jam Keluar")], serial(10, 9, 20)) {
		t.Errorf("times must be Jakarta wall-clock serials: in %q out %q", first[colIndex(t, h, "Jam Masuk")], first[colIndex(t, h, "Jam Keluar")])
	}
	if first[colIndex(t, h, "Netto (kg)")] != "7250" || !closeTo(first[colIndex(t, h, "Netto (ton)")], 7.25) || first[colIndex(t, h, "Berat Masuk (kg)")] != "12480" {
		t.Errorf("weights must be numbers in kg and ton: %v", first)
	}
	if rows[2][colIndex(t, h, "Kategori")] != "TPS 3R" || rows[3][colIndex(t, h, "Kategori")] != "Fresh Waste" {
		t.Errorf("order by time: %v", rows)
	}

	// Filters apply exactly as in the list.
	rows = sheetRows(t, e.get("/api/receipts/export?date_from=2026-11-10&date_to=2026-11-10&category_id="+itoa(f.catTPS), f.managerTok).Body)
	if len(rows) != 2 {
		t.Errorf("category filter: %d rows", len(rows))
	}
	if r := e.get("/api/receipts/export?date_from=kemarin", f.managerTok); r.Code != 422 {
		t.Errorf("bad filter must fail like the list: %d", r.Code)
	}

	// Outputs: production and delivery separately.
	prod := sheetRows(t, e.get("/api/outputs/export?kind=production&date_from=2026-11-10&date_to=2026-11-10", f.headTok).Body)
	del := sheetRows(t, e.get("/api/outputs/export?kind=delivery&date_from=2026-11-10&date_to=2026-11-10", f.headTok).Body)
	if len(prod) != 5 || len(del) != 2 { // 4 production rows on 10 Nov (RDF x2, LFW, residue), 1 delivery
		t.Fatalf("production %d rows, delivery %d rows", len(prod), len(del))
	}
	dh := del[0]
	if del[1][colIndex(t, dh, "Jenis")] != "Pengiriman" || del[1][colIndex(t, dh, "Netto (kg)")] != "17880" || del[1][colIndex(t, dh, "Tujuan")] != "PT. INDOCEMENT TUNGGAL PRAKARSA" {
		t.Errorf("delivery row: %v", del[1])
	}

	// J-05: Pelihat has no export; J-06: every export is audited.
	for _, p := range []string{"/api/receipts/export", "/api/outputs/export"} {
		if r := e.get(p, f.viewerTok); r.Code != 403 {
			t.Errorf("viewer %s: want 403, got %d", p, r.Code)
		}
		if r := e.get(p, ""); r.Code != 401 {
			t.Errorf("anonymous %s: want 401, got %d", p, r.Code)
		}
	}
	if n := e.auditCount(`action='export' AND entity='receipts'`); n != 2 { // admin's and the category one; the invalid request left no trace
		t.Errorf("receipt exports audited: %d", n)
	}
	if n := e.auditCount(`action='export' AND entity='outputs' AND (new_values->>'rows')::int = 1`); n != 1 {
		t.Errorf("delivery export audited with its row count: %d", n)
	}
	if n := e.auditCount(`action='export' AND user_id IS NULL`); n != 0 {
		t.Error("exports must name the user")
	}
}

// J-04: tens of thousands of rows are written through the stream writer.
func TestLargeExport(t *testing.T) {
	if testing.Short() {
		t.Skip("large export")
	}
	e := newEnv(t)
	f := e.setup()
	var uid int64
	if err := e.pool.QueryRow(e.ctx(), "SELECT id FROM users WHERE username = 't_plant_manager'").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	const n = 30000
	if _, err := e.pool.Exec(e.ctx(), `
		INSERT INTO receipts (tx_date, shift, category_id, plate_no, time_in, time_out, duration_min, weight_in_kg, weight_out_kg, net_kg, created_by)
		SELECT '2026-11-05', 1, $1, 'B ' || g, '2026-11-05 09:00+07', '2026-11-05 09:10+07', 10, 12000, 5000, 7000, $2
		FROM generate_series(1, $3) g`, f.catFresh, uid, n); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	r := e.get("/api/receipts/export?date_from=2026-11-05&date_to=2026-11-05", f.managerTok)
	if r.Code != 200 {
		t.Fatalf("export: %d", r.Code)
	}
	if rows := sheetRows(t, r.Body); len(rows) != n+1 {
		t.Errorf("want %d rows, got %d", n+1, len(rows))
	}
	t.Logf("%d rows exported in %v (%d KB)", n, time.Since(start), len(r.Body)/1024)
}

// ---- J-03: reports per category, equal to the dashboard ----------------------------------------------

func TestReportsPerCategoryMatchDashboard(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	q := "?date_from=2026-11-10&date_to=2026-11-10"
	rep := func(kind, extra string) map[string]any {
		t.Helper()
		r := e.get("/api/reports/"+kind+"/"+q+extra, f.headTok)
		if r.Code != 200 {
			t.Fatalf("report %s: %d %s", kind, r.Code, r.Body)
		}
		return r.JSON(t)
	}
	group := func(m map[string]any, name string) map[string]any {
		for _, g := range m["groups"].([]any) {
			if gm := g.(map[string]any); gm["name"] == name {
				return gm
			}
		}
		t.Fatalf("group %q missing in %v", name, m)
		return nil
	}
	d := e.dash(f.managerTok, q)

	// Penerimaan: Fresh Waste 14500 kg / 2 trips, TPS 3R 4000 kg / 1 trip; total 18500.
	p := rep("penerimaan", "")
	fw, tps := group(p, "Fresh Waste"), group(p, "TPS 3R")
	if num(fw, "net_kg") != 14500 || num(fw, "trips") != 2 || num(tps, "net_kg") != 4000 || num(tps, "trips") != 1 || num(p, "net_kg") != 18500 || num(p, "trips") != 3 {
		t.Errorf("penerimaan: %v", p)
	}
	if fw["pct"] != 78.38 || tps["pct"] != 21.62 { // 14500/18500 and 4000/18500
		t.Errorf("percentages: %v %v", fw["pct"], tps["pct"])
	}
	rows := fw["rows"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["d1"] != "JAKARTA BARAT" || rows[0].(map[string]any)["d2"] != "CENGKARENG" {
		t.Errorf("Fresh Waste is split by region and origin: %v", rows)
	}
	if t3 := group(p, "TPS 3R")["rows"].([]any)[0].(map[string]any); t3["d1"] != "JAKARTA TIMUR" || t3["d2"] != "CAKUNG" {
		t.Errorf("TPS 3R split: %v", t3)
	}
	// Same numbers as the dashboard cards (single source of truth).
	if num(fw, "net_kg") != kg(d, "totals", "fresh_waste") || num(fw, "trips") != trips(d, "totals", "fresh_waste") || num(p, "net_kg") != kg(d, "totals", "receipts") {
		t.Error("penerimaan report differs from the dashboard")
	}

	// Produksi: RDF MSW 35760 (two shifts), RDF LFW 5000, residue 17880; the delivery is not production.
	pr := rep("produksi", "")
	msw := group(pr, "RDF MSW")
	if num(msw, "net_kg") != 35760 || len(msw["rows"].([]any)) != 2 || msw["rows"].([]any)[0].(map[string]any)["d1"] != "LINE A" || msw["rows"].([]any)[0].(map[string]any)["d2"] != "Shift 1" {
		t.Errorf("RDF MSW: %v", msw)
	}
	if num(group(pr, "RDF LFW"), "net_kg") != 5000 || num(group(pr, "RESIDU HUMUSOIL"), "net_kg") != 17880 || num(pr, "net_kg") != 58640 || len(pr["groups"].([]any)) != 3 {
		t.Errorf("produksi: %v", pr)
	}
	if num(msw, "net_kg") != kg(d, "totals", "rdf_msw") || num(group(pr, "RDF LFW"), "net_kg") != kg(d, "totals", "rdf_lfw") {
		t.Error("produksi report differs from the dashboard")
	}

	// Pengiriman: per offtaker and product.
	pg := rep("pengiriman", "")
	ind := group(pg, "PT. INDOCEMENT TUNGGAL PRAKARSA")
	row := ind["rows"].([]any)[0].(map[string]any)
	if num(pg, "net_kg") != 17880 || row["d1"] != "RDF MSW" || row["d2"] != "Shift 2" || ind["pct"] != 100.0 || num(pg, "net_kg") != kg(d, "totals", "delivered") {
		t.Errorf("pengiriman: %v", pg)
	}

	// Filters follow the dashboard: shift narrows every report.
	if s1 := rep("penerimaan", "&shift=1"); num(s1, "net_kg") != 11250 { // Fresh 09:00 (7250) + TPS 10:00 (4000)
		t.Errorf("shift 1 receipts: %v", s1["net_kg"])
	}
	d1 := e.dash(f.managerTok, q+"&shift=1")
	if s1 := rep("produksi", "&shift=1"); num(s1, "net_kg") != kg(d1, "totals", "rdf_msw")+kg(d1, "totals", "rdf_lfw")+17880 {
		t.Errorf("shift 1 production: %v", s1["net_kg"])
	}
	if lf := rep("penerimaan", "&category_id="+itoa(f.catTPS)); num(lf, "net_kg") != 4000 || len(lf["groups"].([]any)) != 1 {
		t.Errorf("category filter: %v", lf)
	}

	// An empty period is an empty report, not an error.
	if em := e.get("/api/reports/penerimaan/?date_from=2020-01-01&date_to=2020-01-02", f.headTok).JSON(t); num(em, "net_kg") != 0 || len(em["groups"].([]any)) != 0 {
		t.Errorf("empty period: %v", em)
	}

	// Validation and access.
	for _, bad := range []string{"/api/reports/lainnya/", "/api/reports/penerimaan/?date_from=x", "/api/reports/penerimaan/?date_from=2026-11-10&date_to=2026-11-01", "/api/reports/penerimaan/?shift=7"} {
		if r := e.get(bad, f.headTok); r.Code != 422 {
			t.Errorf("%s: want 422, got %d", bad, r.Code)
		}
	}
	for name, tok := range map[string]string{"admin timbangan": f.adminTok, "pelihat": f.viewerTok} {
		for _, p := range []string{"/api/reports/penerimaan/", "/api/reports/penerimaan/export"} {
			if r := e.get(p, tok); r.Code != 403 {
				t.Errorf("%s %s: want 403, got %d", name, p, r.Code)
			}
		}
	}
}

func TestReportExport(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	r := e.get("/api/reports/penerimaan/export?date_from=2026-11-10&date_to=2026-11-10", f.managerTok)
	if r.Code != 200 {
		t.Fatalf("export: %d %s", r.Code, r.Body)
	}
	rows := sheetRows(t, r.Body)
	// header, period line, Fresh Waste detail + subtotal, TPS 3R detail + subtotal, total
	if len(rows) != 7 {
		t.Fatalf("rows: %d %v", len(rows), rows)
	}
	h := rows[0]
	if h[colIndex(t, h, "Tonase (kg)")] == "" || colIndex(t, h, "Ritase") != 3 {
		t.Errorf("header: %v", h)
	}
	last := rows[len(rows)-1]
	if last[0] != "TOTAL" || last[3] != "3" || last[4] != "18500" || !closeTo(last[5], 18.5) || !closeTo(last[6], 100) {
		t.Errorf("total row: %v", last)
	}
	if rows[3][0] != "Subtotal Fresh Waste" || rows[3][4] != "14500" {
		t.Errorf("subtotal row: %v", rows[3])
	}
	if n := e.auditCount(`action='export' AND entity='report_penerimaan'`); n != 1 {
		t.Errorf("report export audited: %d", n)
	}

	// A shift filter shows in the file name and the period line, so it cannot pass for the full report.
	r = e.get("/api/reports/penerimaan/export?date_from=2026-11-10&date_to=2026-11-10&shift=1", f.managerTok)
	if cd := r.Header.Get("Content-Disposition"); !strings.Contains(cd, "_shift-1.xlsx") {
		t.Errorf("file name of a shift report: %s", cd)
	}
	if rows := sheetRows(t, r.Body); rows[1][0] != "Periode 10/11/2026 s/d 10/11/2026 - Shift 1 (08-16)" {
		t.Errorf("period line: %q", rows[1][0])
	}
}

// Exports show dates the way the app does (dd/mm/yyyy) and keep the column titles frozen.
func TestExportDateFormatAndFrozenHeader(t *testing.T) {
	e := newEnv(t)
	f := e.setup()
	e.seedDashboard(f)
	r := e.get("/api/receipts/export?date_from=2026-11-10&date_to=2026-11-10", f.managerTok)
	x, err := excelize.OpenReader(bytes.NewReader(r.Body))
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	sheet := x.GetSheetName(0)
	for cell, want := range map[string]string{"A2": "10/11/2026", "I2": "10/11/2026 09:00:00"} {
		got, err := x.GetCellValue(sheet, cell)
		if err != nil || got != want {
			t.Errorf("%s: want %q, got %q (%v)", cell, want, got, err)
		}
	}
	panes, err := x.GetPanes(sheet)
	if err != nil || !panes.Freeze || panes.YSplit != 1 {
		t.Errorf("header not frozen: %+v (%v)", panes, err)
	}
}
