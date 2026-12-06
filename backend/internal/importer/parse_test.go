package importer

import (
	"bytes"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

var receiptHeaders = []string{"Bulan", "Tanggal", "Shift", "Jenis_Produk", "Jenis Kendaraan", "Plat Kendaraan", "No. Pintu", "Wilayah Kota",
	"Kecamatan", "Masuk", "Keluar", "Durasi", "Berat Masuk", "Berat Keluar", "Netto", "Keterangan", "Lokasi Tujuan", "Nama Petugas IN", "Nama Petugas OUT"}

// buildTemplate writes a file shaped like the client's template: two title rows, the header on
// row 11, data from row 12, dates and times as real Excel serial numbers.
func buildTemplate(t *testing.T, sheet string, headers []string, rows [][]any) *bytes.Reader {
	t.Helper()
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", sheet)
	_ = f.SetCellValue(sheet, "G1", "REKAPITULASI PENERIMAAN LM RDF PLANT BANTARGEBANG")
	_ = f.SetCellValue(sheet, "J9", "UNLOADING (HH:MM)")
	_ = f.SetCellValue(sheet, "M9", "WEIGHT (kg)")
	_ = f.SetCellValue(sheet, "J10", "IN")
	_ = f.SetCellValue(sheet, "K10", "OUT")
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 11)
		_ = f.SetCellValue(sheet, cell, h)
	}
	dateStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 14})
	timeStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 20})
	for r, row := range rows {
		for c, v := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, 12+r)
			switch x := v.(type) {
			case time.Time: // a date
				serial := x.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24 // Excel's day 0
				_ = f.SetCellValue(sheet, cell, serial)
				_ = f.SetCellStyle(sheet, cell, cell, dateStyle)
			case time.Duration: // a time of day
				_ = f.SetCellValue(sheet, cell, x.Hours()/24)
				_ = f.SetCellStyle(sheet, cell, cell, timeStyle)
			case nil:
			default:
				_ = f.SetCellValue(sheet, cell, v)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func hm(h, m int) time.Duration { return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute }

func day(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }

func receiptsFile(t *testing.T) *bytes.Reader {
	return buildTemplate(t, "Penerimaan", receiptHeaders, [][]any{
		{"Nov", day(12), 1, "Fresh Waste", "COMPACTOR BESAR", "B 9204 PJA", "0845 B", "JAKARTA BARAT", "CENGKARENG", hm(14, 20), hm(14, 48), "0:28", 12480, 5230, 7250, "ok", "BUNKER MSW", "Budi", "Ani"},
		{"Nov", "12/11/2026", nil, "TPS 3R", nil, "b 9311 pja", nil, "JAKARTA TIMUR", "CAKUNG", "15:00", "15:30", nil, "13.000", 5000, nil, nil, nil, nil, nil}, // text date and times
		{nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, "0:00", nil, nil, 0, nil, nil, nil, nil},                                                        // empty row with formulas
		{},
		{"Nov", day(11), 3, "Fresh Waste", nil, "B 9100 PJA", nil, nil, nil, hm(23, 50), hm(0, 20), nil, 10000, 4000, nil, nil, nil, nil, nil},
	})
}

func TestParseFindsHeaderAndSkipsBlankRows(t *testing.T) {
	rows, err := Parse(receiptsFile(t), Receipts)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("want 3 data rows (the empty and formula-only rows skipped), got %d: %+v", len(rows), rows)
	}
	if rows[0].RowNo != 12 || rows[1].RowNo != 13 || rows[2].RowNo != 16 {
		t.Errorf("row numbers must be the sheet's own: %d %d %d", rows[0].RowNo, rows[1].RowNo, rows[2].RowNo)
	}
	c := rows[0].Cells
	if c["plat kendaraan"] != "B 9204 PJA" || c["jenis_produk"] != "Fresh Waste" || c["berat masuk"] != "12480" || c["kecamatan"] != "CENGKARENG" {
		t.Errorf("cells not read by header name: %+v", c)
	}
	if rows[1].Cells["tanggal"] != "12/11/2026" || rows[1].Cells["masuk"] != "15:00" {
		t.Errorf("text cells must stay text: %+v", rows[1].Cells)
	}
}

// The real point of reading raw values: dates and times arrive as serial numbers and still evaluate.
func TestParseThenEvaluateEndToEnd(t *testing.T) {
	rows, err := Parse(receiptsFile(t), Receipts)
	if err != nil {
		t.Fatal(err)
	}
	res, unknown := Evaluate(Receipts, rows, testMasters(), nil, Options{Now: now})
	if len(unknown) != 0 {
		t.Fatalf("unexpected unknowns: %+v", unknown)
	}
	for _, r := range res {
		if r.Status != StatusOK {
			t.Fatalf("row %d: %+v", r.RowNo, r.Problems)
		}
	}
	first := res[0].Parsed
	if first.TxDate.Format("2006-01-02") != "2026-11-12" || first.TimeIn.Format("15:04") != "14:20" || first.NetKg != 7250 {
		t.Errorf("serial date/time not understood: %+v", first)
	}
	if second := res[1].Parsed; second.WeightInKg != 13000 || second.NetKg != 8000 || second.TimeIn.Format("15:04") != "15:00" {
		t.Errorf("text values not understood: %+v", second)
	}
	if third := res[2].Parsed; third.TimeOut.Day() != 12 || third.DurationMin != 30 {
		t.Errorf("midnight crossing: %+v", third)
	}
}

// Columns are found by name: extra and reordered columns change nothing.
func TestParseIgnoresColumnOrderAndExtras(t *testing.T) {
	headers := []string{"Catatan Lain", "Berat Keluar", "Berat Masuk", "Keluar", "Masuk", "Plat Kendaraan", "Jenis_Produk", "Tanggal"}
	file := buildTemplate(t, "Penerimaan", headers, [][]any{
		{"abaikan", 5230, 12480, hm(14, 48), hm(14, 20), "B 1 A", "Fresh Waste", day(12)},
	})
	rows, err := Parse(file, Receipts)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%v %v", rows, err)
	}
	if _, has := rows[0].Cells["catatan lain"]; has {
		t.Error("unknown columns must be ignored")
	}
	res, _ := Evaluate(Receipts, rows, testMasters(), nil, Options{Now: now})
	if res[0].Status != StatusOK || res[0].Parsed.NetKg != 7250 {
		t.Errorf("%+v", res[0])
	}
}

func TestParseOutputsSheet(t *testing.T) {
	headers := []string{"Bulan", "Tanggal", "Shift", "Jenis_Produk", "Plat Kendaraan", "Pengemudi", "Lokasi Tujuan", "Masuk", "Keluar", "Durasi", "Berat Masuk", "Berat Keluar", "Netto", "Line", "Nama Petugas IN", "Nama Petugas OUT"}
	file := buildTemplate(t, "Hasil Produksi & Pengiriman", headers, [][]any{
		{"Nov", day(12), 1, "Fresh Waste", "B 9047 KIU", "YAHYA", "PT. INDOCEMENT TUNGGAL PRAKARSA", hm(12, 45), hm(13, 19), nil, 13120, 31000, nil, "LINE A", nil, nil},
	})
	rows, err := Parse(file, Outputs)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%v %v", rows, err)
	}
	res, _ := Evaluate(Outputs, rows, testMasters(), nil, Options{Now: now})
	if res[0].Status != StatusOK || res[0].Parsed.NetKg != 17880 {
		t.Errorf("%+v", res[0])
	}
}

// G-09: wrong files fail with a clear reason and no rows.
func TestParseRejectsWrongFiles(t *testing.T) {
	wrongSheet := buildTemplate(t, "Lembar1", receiptHeaders, nil)
	if _, err := Parse(wrongSheet, Receipts); !errors.Is(err, ErrNoSheet) {
		t.Errorf("a file without the Penerimaan sheet: %v", err)
	}
	// The outputs sheet name when asking for receipts is also "no sheet".
	if _, err := Parse(buildTemplate(t, "Hasil Produksi & Pengiriman", receiptHeaders, nil), Receipts); !errors.Is(err, ErrNoSheet) {
		t.Errorf("wrong kind for the file: %v", err)
	}
	noHeader := buildTemplate(t, "Penerimaan", []string{"Foo", "Bar", "Baz"}, [][]any{{1, 2, 3}})
	if _, err := Parse(noHeader, Receipts); !errors.Is(err, ErrNoHeader) {
		t.Errorf("a sheet without the expected headers: %v", err)
	}
	missingOne := buildTemplate(t, "Penerimaan", []string{"Tanggal", "Jenis_Produk", "Plat Kendaraan", "Masuk", "Keluar", "Berat Masuk"}, nil)
	if _, err := Parse(missingOne, Receipts); !errors.Is(err, ErrNoHeader) {
		t.Errorf("a required header missing: %v", err)
	}
	if _, err := Parse(bytes.NewReader([]byte("this is not a spreadsheet")), Receipts); err == nil {
		t.Error("garbage must be rejected")
	}
	if _, err := Parse(bytes.NewReader(nil), Receipts); err == nil {
		t.Error("an empty file must be rejected")
	}
	if _, err := Parse(receiptsFile(t), Kind("nope")); err == nil {
		t.Error("an unknown kind must be rejected")
	}
}

// Thousands of formatted empty rows, as in the client's template, must not slow or break the read.
func TestParseSkipsThousandsOfEmptyRows(t *testing.T) {
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Penerimaan")
	for i, h := range receiptHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 11)
		_ = f.SetCellValue("Penerimaan", cell, h)
	}
	_ = f.SetCellValue("Penerimaan", "F12", "B 1 A")
	_ = f.SetCellValue("Penerimaan", "B12", 46338)
	_ = f.SetCellValue("Penerimaan", "J12", 0.5972222222222222)
	_ = f.SetCellValue("Penerimaan", "K12", 0.6166666666666667)
	_ = f.SetCellValue("Penerimaan", "M12", 9000)
	_ = f.SetCellValue("Penerimaan", "N12", 3000)
	_ = f.SetCellValue("Penerimaan", "D12", "Fresh Waste")
	empty, _ := f.NewStyle(&excelize.Style{NumFmt: 14})
	_ = f.SetCellStyle("Penerimaan", "A13", "S24463", empty) // formatted but empty, like the template
	_ = f.SetCellValue("Penerimaan", "L24463", "0:00")
	var buf bytes.Buffer
	_ = f.Write(&buf)

	start := time.Now()
	rows, err := Parse(bytes.NewReader(buf.Bytes()), Receipts)
	if err != nil || len(rows) != 1 {
		t.Fatalf("%v rows, err %v", len(rows), err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

func TestParseRowLimit(t *testing.T) {
	f := excelize.NewFile()
	f.SetSheetName("Sheet1", "Penerimaan")
	sw, err := f.NewStreamWriter("Penerimaan")
	if err != nil {
		t.Fatal(err)
	}
	for r := 1; r <= 10; r++ {
		_ = sw.SetRow(fmt.Sprintf("A%d", r), []any{})
	}
	hdr := make([]any, len(receiptHeaders))
	for i, h := range receiptHeaders {
		hdr[i] = h
	}
	_ = sw.SetRow("A11", hdr)
	for r := 12; r < 12+MaxRows+1; r++ {
		row := make([]any, 14)
		row[5], row[12], row[13] = fmt.Sprintf("B %d", r), 9000, 3000
		_ = sw.SetRow(fmt.Sprintf("A%d", r), row)
	}
	_ = sw.Flush()
	var buf bytes.Buffer
	_ = f.Write(&buf)
	if _, err := Parse(bytes.NewReader(buf.Bytes()), Receipts); !errors.Is(err, ErrTooManyRows) {
		t.Errorf("more than %d rows must be refused, got %v", MaxRows, err)
	}
}
