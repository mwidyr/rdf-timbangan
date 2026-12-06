package importer

import (
	"bytes"
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
)

// Checks the parser against the client's real template (the file is theirs and is not in the repo):
//
//	IMPORT_TEMPLATE_PATH="$HOME/Downloads/TEMPLATE TIMBANGAN RDF BANTARGEBANG.xlsx" go test ./internal/importer -run RealTemplate -v
//
// The shipped template has the headers and tens of thousands of formatted empty rows, but no data,
// so a correct read finds the header on row 11 and zero data rows, for both sheets, quickly.
func TestRealTemplateHasNoDataRows(t *testing.T) {
	path := os.Getenv("IMPORT_TEMPLATE_PATH")
	if path == "" {
		t.Skip("IMPORT_TEMPLATE_PATH not set")
	}
	for _, kind := range []Kind{Receipts, Outputs} {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := Parse(f, kind)
		f.Close()
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if len(rows) != 0 {
			t.Errorf("%s: the empty template should yield no data rows, got %d (first: %+v)", kind, len(rows), rows[0])
		}
	}
}

// Fills in a copy of the real template the way a user would (typing into the formatted cells), then
// reads it back. This exercises the real file's quirks: styles, dropdown validations, merged title
// cells and the 24,000 empty rows below the data.
func TestRealTemplateFilledIn(t *testing.T) {
	path := os.Getenv("IMPORT_TEMPLATE_PATH")
	if path == "" {
		t.Skip("IMPORT_TEMPLATE_PATH not set")
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	const sheet = "Penerimaan"
	set := func(cell string, v any) {
		if err := f.SetCellValue(sheet, cell, v); err != nil {
			t.Fatal(err)
		}
	}
	// Row 12: serial date and times, the way Excel stores a date typed into a date-formatted cell.
	set("B12", 46338)
	set("D12", "Fresh Waste")
	set("E12", "COMPACTOR BESAR")
	set("F12", "B 9204 PJA")
	set("G12", "0845 B")
	set("H12", "JAKARTA BARAT")
	set("I12", "CENGKARENG")
	set("J12", 0.5972222222222222)
	set("K12", 0.6166666666666667)
	set("M12", 12480)
	set("N12", 5230)
	// Row 13: text date and times.
	set("B13", "11/11/2026")
	set("D13", "TPS 3R")
	set("F13", "b 9311 pja.")
	set("J13", "15:00")
	set("K13", "15:30")
	set("M13", "13.000")
	set("N13", 5000)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(bytes.NewReader(buf.Bytes()), Receipts)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].RowNo != 12 || rows[1].RowNo != 13 {
		t.Fatalf("want the two typed rows 12 and 13, got %+v", rows)
	}
	res, unknown := Evaluate(Receipts, rows, testMasters(), nil, Options{Now: now})
	if len(unknown) != 0 || res[0].Status != StatusOK || res[1].Status != StatusOK {
		t.Fatalf("typed rows must evaluate cleanly: %+v %+v", res, unknown)
	}
	if p := res[0].Parsed; p.NetKg != 7250 || p.TimeIn.Format("2006-01-02 15:04") != "2026-11-12 14:20" || p.PlateNo != "B 9204 PJA" {
		t.Errorf("row 12: %+v", p)
	}
	if p := res[1].Parsed; p.NetKg != 8000 || p.PlateNo != "B 9311 PJA" || p.TimeIn.Format("2006-01-02") != "2026-11-11" {
		t.Errorf("row 13: %+v", p)
	}
}
