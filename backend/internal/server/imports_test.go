package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// ---- fixtures ------------------------------------------------------------------------------------

var importReceiptHeaders = []string{"Bulan", "Tanggal", "Shift", "Jenis_Produk", "Jenis Kendaraan", "Plat Kendaraan", "No. Pintu", "Wilayah Kota",
	"Kecamatan", "Masuk", "Keluar", "Durasi", "Berat Masuk", "Berat Keluar", "Netto", "Keterangan", "Lokasi Tujuan", "Nama Petugas IN", "Nama Petugas OUT"}

var importOutputHeaders = []string{"Bulan", "Tanggal", "Shift", "Jenis_Produk", "Plat Kendaraan", "Pengemudi", "Lokasi Tujuan", "Masuk", "Keluar",
	"Durasi", "Berat Masuk", "Berat Keluar", "Netto", "Line", "Nama Petugas IN", "Nama Petugas OUT"}

// xlsx builds a file shaped like the client's template (header on row 11, data from row 12).
func xlsx(t *testing.T, sheet string, headers []string, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", sheet)
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 11)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for r, row := range rows {
		for c, v := range row {
			if v == nil {
				continue
			}
			cell, _ := excelize.CoordinatesToCellName(c+1, 12+r)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// receipt rows: serial dates (46338 = 12 Nov 2026) and time fractions (0.5972 = 14:20).
func receiptsXLSX(t *testing.T, extra ...[]any) []byte {
	rows := [][]any{
		{"Nov", 46338, 1, "Fresh Waste", "COMPACTOR BESAR", "B 9204 PJA", "0845 B", "JAKARTA BARAT", "CENGKARENG", 0.5972222222222222, 0.6166666666666667, nil, 12480, 5230, 7250, "ok", "BUNKER MSW", "Budi", "Ani"},
		{"Nov", "11/11/2026", nil, "TPS 3R", nil, "b 9311 pja.", nil, "JAKARTA TIMUR", "CAKUNG", "15:00", "15:30", nil, 13000, 5000, nil, nil, nil, nil, nil},
		{"Nov", "2026-11-10", nil, "Fresh Waste", nil, "B 9100 PJA", nil, nil, "TAMANSARI", "23:50", "00:20", nil, 10000, 4000, nil, nil, nil, nil, nil},
	}
	return xlsx(t, "Penerimaan", importReceiptHeaders, append(rows, extra...))
}

type upload struct {
	kind, filename string
	data           []byte
}

func (e *env) uploadFile(tok string, u upload) resp {
	e.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if u.kind != "" {
		_ = mw.WriteField("kind", u.kind)
	}
	if u.data != nil {
		fw, _ := mw.CreateFormFile("file", u.filename)
		_, _ = fw.Write(u.data)
	}
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/imports/", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return resp{Code: rec.Code, Body: rec.Body.Bytes()}
}

func (e *env) mustUpload(tok string, u upload) map[string]any {
	e.t.Helper()
	r := e.uploadFile(tok, u)
	if r.Code != 201 {
		e.t.Fatalf("upload: %d %s", r.Code, r.Body)
	}
	return r.JSON(e.t)
}

func batchID(m map[string]any) int { return num(m["batch"].(map[string]any), "id") }
func summ(m map[string]any, key string) int {
	return int(m["summary"].(map[string]any)[key].(float64))
}

func (e *env) count(table string) int64 { return e.scalar("SELECT count(*) FROM " + table).(int64) }

func (e *env) importer() (tok string, f fixture) {
	f = e.setup()
	return f.managerTok, f
}

// ---- G-01: a clean file previews first, writes nothing, then imports on confirm ----------------

func TestImportReceiptsPreviewThenConfirm(t *testing.T) {
	e := newEnv(t)
	tok, _ := e.importer()

	// "TAMANSARI" is spelled differently from the master's "TAMAN SARI" and must still match.
	pv := e.mustUpload(tok, upload{"receipts", "penerimaan.xlsx", receiptsXLSX(t)})
	if summ(pv, "total") != 3 || summ(pv, "ok") != 3 || summ(pv, "problem") != 0 || summ(pv, "duplicate") != 0 {
		t.Fatalf("preview summary: %v", pv["summary"])
	}
	if len(pv["unknown"].([]any)) != 0 {
		t.Errorf("nothing should be unknown: %v", pv["unknown"])
	}
	if len(pv["sample"].([]any)) != 3 {
		t.Errorf("a sample of rows is expected: %v", pv["sample"])
	}
	if e.count("receipts") != 0 {
		t.Fatal("a preview must not write transactions")
	}
	if e.auditCount(`entity='import_batches'`) != 0 {
		t.Fatal("a preview must not be audited as a data change")
	}

	id := batchID(pv)
	r := e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", id), tok, map[string]any{})
	if r.Code != 200 {
		t.Fatalf("confirm: %d %s", r.Code, r.Body)
	}
	if e.count("receipts") != 3 {
		t.Fatalf("want 3 receipts, got %d", e.count("receipts"))
	}

	// Every imported row is derived by the server, cleaned and linked to its batch.
	var plate, region, origin string
	var net, shift, dur int
	var txDate string
	err := e.pool.QueryRow(context.Background(),
		`SELECT r.plate_no, rg.name, o.name, r.net_kg, r.shift, r.duration_min, to_char(r.tx_date, 'YYYY-MM-DD')
		 FROM receipts r JOIN regions rg ON rg.id = r.region_id JOIN origins o ON o.id = r.origin_id
		 WHERE r.import_batch_id = $1 AND r.plate_no = 'B 9204 PJA'`, id).Scan(&plate, &region, &origin, &net, &shift, &dur, &txDate)
	if err != nil || net != 7250 || shift != 1 || dur != 28 || txDate != "2026-11-12" || region != "JAKARTA BARAT" || origin != "CENGKARENG" {
		t.Errorf("first row: %v %v %v net=%d shift=%d dur=%d date=%s (%v)", plate, region, origin, net, shift, dur, txDate, err)
	}
	var cleaned int64
	_ = e.pool.QueryRow(context.Background(), `SELECT count(*) FROM receipts WHERE plate_no = 'B 9311 PJA' AND import_batch_id = $1`, id).Scan(&cleaned)
	if cleaned != 1 {
		t.Error("the plate 'b 9311 pja.' must be cleaned to 'B 9311 PJA'")
	}
	var crossing int
	_ = e.pool.QueryRow(context.Background(), `SELECT duration_min FROM receipts WHERE plate_no = 'B 9100 PJA'`).Scan(&crossing)
	if crossing != 30 {
		t.Errorf("a truck leaving after midnight lasts 30 minutes, got %d", crossing)
	}

	// One audit entry for the whole batch; raw rows are discarded; history lists the batch.
	if e.auditCount(`action='create' AND entity='import_batches' AND entity_id=$1 AND (new_values->>'imported_rows')::int = 3`, fmt.Sprint(id)) != 1 {
		t.Error("exactly one audit entry for the batch, with the imported count")
	}
	// ...and one `create` entry per imported row, with its values and where it came from, so the
	// per-transaction history is not empty for imported data.
	if n := e.auditCount(`entity='receipts' AND action='create' AND reason = $1 AND new_values ? 'plate_no' AND new_values ? 'tx_date'`, fmt.Sprintf("impor batch %d", id)); n != 3 {
		t.Errorf("one audit entry per imported row: got %d, want 3", n)
	}
	var firstID int64
	if err := e.pool.QueryRow(e.ctx(), "SELECT min(id) FROM receipts").Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	if r := e.do("GET", fmt.Sprintf("/api/receipts/%d/history", firstID), tok, nil); r.Code != 200 || len(r.JSON(t)["items"].([]any)) != 1 {
		t.Errorf("an imported row has a history entry: %d %s", r.Code, r.Body)
	}
	if n := e.scalar("SELECT count(*) FROM import_rows WHERE batch_id = $1", id).(int64); n != 0 {
		t.Errorf("raw rows must be removed after confirming, %d left", n)
	}
	h := e.do("GET", "/api/imports/", tok, nil)
	var history []map[string]any
	_ = json.Unmarshal(h.Body, &history)
	if len(history) != 1 || history[0]["filename"] != "penerimaan.xlsx" || num(history[0], "imported_rows") != 3 || history[0]["created_by_name"] == "" {
		t.Errorf("history: %s", h.Body)
	}
	// Confirming again is refused.
	if r := e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", id), tok, map[string]any{}); r.Code != 409 {
		t.Errorf("a second confirm: want 409, got %d", r.Code)
	}
}

// G-02
func TestImportOutputs(t *testing.T) {
	e := newEnv(t)
	tok, _ := e.importer()
	file := xlsx(t, "Hasil Produksi & Pengiriman", importOutputHeaders, [][]any{
		{"Nov", 46338, 1, "RDF MSW", "B 9047 KIU", "YAHYA", "PT. INDOCEMENT TUNGGAL PRAKARSA", 0.53125, 0.5548611111111111, nil, 13120, 31000, nil, "LINE A", nil, nil},
		{"Nov", 46338, 1, "RDF MSW", "B 9500 AAA", "yahya", "gudang baru", "10:00", "10:20", nil, 9000, 3000, nil, "LINE B", nil, nil},
	})
	pv := e.mustUpload(tok, upload{"outputs", "produksi.xlsx", file})
	if summ(pv, "ok") != 2 {
		t.Fatalf("%v", pv)
	}
	if r := e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", batchID(pv)), tok, nil); r.Code != 200 {
		t.Fatalf("confirm: %d %s", r.Code, r.Body)
	}
	delivery := e.do("GET", "/api/outputs/?kind=delivery", tok, nil).JSON(t)
	production := e.do("GET", "/api/outputs/?kind=production", tok, nil).JSON(t)
	if num(delivery, "total") != 1 || num(production, "total") != 1 {
		t.Errorf("one delivery and one production expected: %v / %v", delivery["total"], production["total"])
	}
	item := delivery["items"].([]any)[0].(map[string]any)
	if num(item, "net_kg") != 17880 || item["driver"] != "YAHYA" || item["line"] != "LINE A" {
		t.Errorf("delivery row: %v", item)
	}
}

// G-03, G-10: unknown values are mapped by the admin; rows that stay wrong are skipped, the rest import.
func TestImportMappingAndPartialImport(t *testing.T) {
	e := newEnv(t)
	tok, _ := e.importer()
	file := receiptsXLSX(t,
		[]any{"Nov", 46338, nil, "Fresh Waste", nil, "B 1 A", nil, nil, "TAMAN SARI BARU", "09:00", "09:30", nil, 9000, 3000},
		[]any{"Nov", 46338, nil, "Fresh Waste", nil, "B 2 B", nil, nil, "TAMAN SARI BARU", "10:00", "10:30", nil, 9000, 3000},
		[]any{"Nov", 46338, nil, "Fresh Waste", nil, "B 3 C", nil, nil, nil, "11:00", "11:30", nil, 3000, 9000}, // empty weight larger than loaded weight
	)
	pv := e.mustUpload(tok, upload{"receipts", "x.xlsx", file})
	if summ(pv, "ok") != 3 || summ(pv, "problem") != 3 {
		t.Fatalf("3 good rows and 3 problems expected: %v", pv["summary"])
	}
	unknown := pv["unknown"].([]any)
	if len(unknown) != 1 || num(unknown[0].(map[string]any), "count") != 2 || unknown[0].(map[string]any)["field"] != "origin" {
		t.Fatalf("one unknown origin used twice expected: %v", unknown)
	}
	key := unknown[0].(map[string]any)["key"].(string)
	id := batchID(pv)

	// Checking with a mapping writes nothing but shows the new outcome.
	origin := e.idByName("origins", "TAMAN SARI")
	ev := e.do("POST", fmt.Sprintf("/api/imports/%d/evaluate", id), tok, map[string]any{"mapping": map[string]any{"origin": map[string]any{key: origin}}})
	if ev.Code != 200 || summ(ev.JSON(t), "ok") != 5 || summ(ev.JSON(t), "problem") != 1 || len(ev.JSON(t)["unknown"].([]any)) != 0 {
		t.Fatalf("evaluate with mapping: %d %s", ev.Code, ev.Body)
	}
	if e.count("receipts") != 0 {
		t.Fatal("evaluate must not write")
	}

	// The problems report names the row and column; it is a CSV that opens in Excel.
	csvResp := e.do("POST", fmt.Sprintf("/api/imports/%d/problems", id), tok, map[string]any{"mapping": map[string]any{"origin": map[string]any{key: origin}}})
	body := string(csvResp.Body)
	if csvResp.Code != 200 || !strings.HasPrefix(body, "\xEF\xBB\xBFBaris,Status,Kolom,Masalah") || !strings.Contains(body, "Berat Keluar") || !strings.Contains(body, "B 3 C") {
		t.Errorf("problems csv: %d %q", csvResp.Code, body)
	}

	r := e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", id), tok, map[string]any{"mapping": map[string]any{"origin": map[string]any{key: origin}}})
	if r.Code != 200 {
		t.Fatalf("confirm: %d %s", r.Code, r.Body)
	}
	if e.count("receipts") != 5 {
		t.Fatalf("the 5 valid rows must be imported, got %d", e.count("receipts"))
	}
	b := r.JSON(t)["batch"].(map[string]any)
	if num(b, "imported_rows") != 5 || num(b, "skipped_rows") != 1 || b["status"] != "imported" {
		t.Errorf("batch counts: %v", b)
	}
}

// Rows with problems are skipped even when the admin confirms without a mapping.
func TestImportConfirmWithoutMappingSkipsProblemRows(t *testing.T) {
	e := newEnv(t)
	tok, _ := e.importer()
	pv := e.mustUpload(tok, upload{"receipts", "x.xlsx", receiptsXLSX(t,
		[]any{"Nov", 46338, nil, "Fresh Waste", nil, "B 1 A", nil, nil, "ASAL ASING", "09:00", "09:30", nil, 9000, 3000})})
	if r := e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", batchID(pv)), tok, nil); r.Code != 200 {
		t.Fatalf("%d %s", r.Code, r.Body)
	}
	if e.count("receipts") != 3 {
		t.Errorf("only the 3 clean rows must be imported, got %d", e.count("receipts"))
	}
}

// G-04: a netto that disagrees with the weights is a warning; the row imports with the server's value.
func TestImportWarnsAboutWrongNetto(t *testing.T) {
	e := newEnv(t)
	tok, _ := e.importer()
	file := xlsx(t, "Penerimaan", importReceiptHeaders, [][]any{
		{"Nov", 46338, nil, "Fresh Waste", nil, "B 1 A", nil, nil, nil, "09:00", "09:30", nil, 12480, 5230, 7000},
	})
	pv := e.mustUpload(tok, upload{"receipts", "x.xlsx", file})
	if summ(pv, "ok") != 1 || summ(pv, "warnings") != 1 {
		t.Fatalf("%v", pv["summary"])
	}
	e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", batchID(pv)), tok, nil)
	if got := e.scalar("SELECT net_kg FROM receipts WHERE plate_no = 'B 1 A'"); got != int32(7250) {
		t.Errorf("the server's net (7250) must be stored, got %v", got)
	}
}

// G-07, G-08: importing the same file again, or rows that already exist, never duplicates data.
func TestImportDoesNotDuplicate(t *testing.T) {
	e := newEnv(t)
	tok, f := e.importer()
	data := receiptsXLSX(t)

	first := e.mustUpload(tok, upload{"receipts", "x.xlsx", data})
	e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", batchID(first)), tok, nil)
	if e.count("receipts") != 3 {
		t.Fatal("setup")
	}

	again := e.mustUpload(tok, upload{"receipts", "x.xlsx", data})
	if num(again, "already_imported_batch") != batchID(first) {
		t.Errorf("the previous import of the same file should be reported: %v", again["already_imported_batch"])
	}
	prev, _ := again["previous_imports"].([]any)
	if len(prev) != 1 || num(prev[0].(map[string]any), "imported_rows") != 3 || prev[0].(map[string]any)["same_content"] != true {
		t.Errorf("the rows brought in by the earlier import must be reported: %v", again["previous_imports"])
	}
	if summ(again, "ok") != 0 || summ(again, "duplicate") != 3 {
		t.Fatalf("all rows are duplicates: %v", again["summary"])
	}
	r := e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", batchID(again)), tok, nil)
	if r.Code != 422 || e.count("receipts") != 3 {
		t.Errorf("a repeated import must be refused and add nothing: %d, %d rows", r.Code, e.count("receipts"))
	}

	// A row that was keyed in by hand earlier counts as a duplicate too.
	e.mustCreate("/api/receipts/", f.managerTok, clone(f.receipt(12, 8, 0), map[string]any{
		"plate_no": "B 7777 ZZZ", "time_in": at(12, 8, 0), "time_out": at(12, 8, 30), "weight_in_kg": 8000, "weight_out_kg": 3000}))
	file := receiptsXLSX(t, []any{"Nov", 46338, nil, "Fresh Waste", nil, "B 7777 ZZZ", nil, nil, nil, "08:00", "08:30", nil, 8000, 3000})
	third := e.mustUpload(tok, upload{"receipts", "y.xlsx", file})
	if summ(third, "duplicate") != 4 || summ(third, "ok") != 0 {
		t.Errorf("the hand-entered row must be flagged as an existing duplicate too: %v", third["summary"])
	}
}

// G-09, G-12: wrong files and wrong requests.
func TestImportRejectsBadUploads(t *testing.T) {
	e := newEnv(t)
	tok, _ := e.importer()
	good := receiptsXLSX(t)
	cases := []struct {
		name  string
		u     upload
		field string
		code  int
	}{
		{"unknown kind", upload{"widgets", "x.xlsx", good}, "kind", 422},
		{"missing kind", upload{"", "x.xlsx", good}, "kind", 422},
		{"missing file", upload{"receipts", "", nil}, "file", 422},
		{"CSV instead of xlsx", upload{"receipts", "data.csv", []byte("a,b,c")}, "file", 422},
		{"old .xls", upload{"receipts", "data.xls", good}, "file", 422},
		{"not a spreadsheet", upload{"receipts", "x.xlsx", []byte("hello")}, "file", 422},
		{"outputs file uploaded as receipts", upload{"receipts", "x.xlsx", xlsx(t, "Hasil Produksi & Pengiriman", importOutputHeaders, nil)}, "file", 422},
		{"template without data rows", upload{"receipts", "x.xlsx", xlsx(t, "Penerimaan", importReceiptHeaders, nil)}, "file", 422},
		{"sheet with other columns", upload{"receipts", "x.xlsx", xlsx(t, "Penerimaan", []string{"A", "B"}, [][]any{{1, 2}})}, "file", 422},
		{"file over 20 MB", upload{"receipts", "x.xlsx", bytes.Repeat([]byte{0}, 21<<20)}, "", 413},
	}
	if r := e.uploadFile(tok, upload{"receipts", "x.xlsx", bytes.Repeat([]byte{0}, 21<<20)}); r.JSON(t)["error"] != "File terlalu besar (maksimal 20 MB)" {
		t.Errorf("oversized upload message: %s", r.Body)
	}
	// A request that is not a proper upload at all is "invalid", not "too big".
	bad := httptest.NewRequest("POST", "/api/imports/", strings.NewReader("bukan multipart"))
	bad.Header.Set("Authorization", "Bearer "+tok)
	bad.Header.Set("Content-Type", "multipart/form-data; boundary=abc")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, bad)
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "Permintaan tidak valid") {
		t.Errorf("malformed upload: %d %s", rec.Code, rec.Body)
	}
	for _, c := range cases {
		r := e.uploadFile(tok, c.u)
		if r.Code != c.code {
			t.Errorf("%s: want %d, got %d %s", c.name, c.code, r.Code, r.Body)
			continue
		}
		if c.field != "" && r.JSON(t)["field"] != c.field {
			t.Errorf("%s: want the error on %q, got %s", c.name, c.field, r.Body)
		}
	}
	if e.count("receipts") != 0 || e.count("import_batches") != 0 {
		t.Error("rejected uploads must leave nothing behind")
	}
}

// Access control, cancel, and unknown ids.
func TestImportAccessAndCancel(t *testing.T) {
	e := newEnv(t)
	tok, f := e.importer()
	pv := e.mustUpload(tok, upload{"receipts", "x.xlsx", receiptsXLSX(t)})
	id := batchID(pv)

	for name, other := range map[string]string{"Admin Timbangan": f.adminTok, "Pelihat": f.viewerTok} {
		for _, c := range []struct{ m, p string }{
			{"GET", "/api/imports/"}, {"POST", fmt.Sprintf("/api/imports/%d/evaluate", id)}, {"POST", fmt.Sprintf("/api/imports/%d/confirm", id)},
			{"POST", fmt.Sprintf("/api/imports/%d/cancel", id)}, {"POST", fmt.Sprintf("/api/imports/%d/problems", id)},
		} {
			if r := e.do(c.m, c.p, other, nil); r.Code != 403 {
				t.Errorf("%s %s %s: want 403, got %d", name, c.m, c.p, r.Code)
			}
		}
		if r := e.uploadFile(other, upload{"receipts", "x.xlsx", receiptsXLSX(t)}); r.Code != 403 {
			t.Errorf("%s upload: want 403, got %d", name, r.Code)
		}
	}
	if r := e.uploadFile("", upload{"receipts", "x.xlsx", receiptsXLSX(t)}); r.Code != 401 {
		t.Errorf("no login: want 401, got %d", r.Code)
	}
	// Kepala Pelaksana may import.
	if r := e.uploadFile(f.headTok, upload{"receipts", "x.xlsx", receiptsXLSX(t)}); r.Code != 201 {
		t.Errorf("SPV upload: want 201, got %d %s", r.Code, r.Body)
	}

	if r := e.do("POST", fmt.Sprintf("/api/imports/%d/cancel", id), tok, nil); r.Code != 200 {
		t.Fatalf("cancel: %d %s", r.Code, r.Body)
	}
	if n := e.scalar("SELECT count(*) FROM import_rows WHERE batch_id = $1", id).(int64); n != 0 {
		t.Error("a cancelled preview must drop its rows")
	}
	if e.auditCount(`entity='import_batches' AND action='delete' AND entity_id=$1 AND new_values->>'status' = 'cancelled'`, fmt.Sprint(id)) != 1 {
		t.Error("cancelling a preview is audited")
	}
	if r := e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", id), tok, nil); r.Code != 409 {
		t.Errorf("confirming a cancelled import: want 409, got %d", r.Code)
	}
	if r := e.do("POST", fmt.Sprintf("/api/imports/%d/evaluate", id), tok, nil); r.Code != 409 {
		t.Errorf("evaluating a cancelled import: want 409, got %d", r.Code)
	}
	if r := e.do("POST", "/api/imports/999999/confirm", tok, nil); r.Code != 404 {
		t.Errorf("unknown batch: want 404, got %d", r.Code)
	}
	if r := e.do("POST", "/api/imports/999999/cancel", tok, nil); r.Code != 404 {
		t.Errorf("cancelling an unknown batch: want 404, got %d", r.Code)
	}
	if e.count("receipts") != 0 {
		t.Error("nothing was confirmed")
	}
}

// The import list is tied to the same dashboard-visible data: imported rows appear in the lists.
func TestImportedRowsAppearInTransactionLists(t *testing.T) {
	e := newEnv(t)
	tok, f := e.importer()
	pv := e.mustUpload(tok, upload{"receipts", "x.xlsx", receiptsXLSX(t)})
	e.do("POST", fmt.Sprintf("/api/imports/%d/confirm", batchID(pv)), tok, nil)

	list := e.do("GET", "/api/receipts/", f.adminTok, nil).JSON(t)
	if num(list, "total") != 3 || num(list["summary"].(map[string]any), "net_kg") != 7250+8000+6000 {
		t.Errorf("imported rows in the list: %v", list["summary"])
	}
	if got := e.do("GET", "/api/weighings/", f.adminTok, nil).JSON(t); num(got, "total") != 3 {
		t.Errorf("imported rows in the combined list: %v", got["total"])
	}
}

var _ = http.StatusOK
