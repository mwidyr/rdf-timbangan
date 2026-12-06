package importer

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"timbangan/internal/timeutil"
)

var now = time.Date(2026, 11, 20, 12, 0, 0, 0, timeutil.Location)

func ptr(i int64) *int64 { return &i }

func testMasters() Masters {
	return Masters{
		Categories:   []Ref{{1, "Fresh Waste", true}, {2, "TPS 3R", true}, {3, "Lama", false}},
		VehicleTypes: []Ref{{10, "COMPACTOR BESAR", true}},
		Regions:      []Ref{{20, "JAKARTA BARAT", true}, {21, "JAKARTA TIMUR", true}},
		Origins: []OriginRef{
			{Ref{30, "CENGKARENG", true}, ptr(20), "kecamatan"},
			{Ref{31, "TAMAN SARI", true}, ptr(20), "kecamatan"},
			{Ref{32, "CAKUNG", true}, ptr(21), "kecamatan"},
			{Ref{33, "TPS 3R Cakung", true}, nil, "tps3r"},
			{Ref{34, "BLACKLIST", true}, nil, "blacklist"},
		},
		Locations: []Ref{{40, "BUNKER MSW", true}, {41, "GUDANG BARU", true}, {42, "PT. INDOCEMENT TUNGGAL PRAKARSA", true}},
		Drivers:   []Ref{{50, "YAHYA", true}},
		Lines:     []Ref{{60, "LINE A", true}},
	}
}

func receiptRow(no int, over map[string]string) RawRow {
	cells := map[string]string{
		"tanggal": "46338", "jenis_produk": "Fresh Waste", "plat kendaraan": "b 9204 pja", "no. pintu": "0845 B",
		"wilayah kota": "JAKARTA BARAT", "kecamatan": "CENGKARENG", "masuk": "14:20", "keluar": "14:48",
		"berat masuk": "12480", "berat keluar": "5230",
	}
	for k, v := range over {
		if v == "" {
			delete(cells, k)
		} else {
			cells[k] = v
		}
	}
	return RawRow{RowNo: no, Cells: cells}
}

func eval(rows ...RawRow) ([]RowResult, []Unknown) {
	return Evaluate(Receipts, rows, testMasters(), nil, Options{Now: now})
}

func hardProblems(r RowResult) []Problem {
	var out []Problem
	for _, p := range r.Problems {
		if !p.Warning {
			out = append(out, p)
		}
	}
	return out
}

func TestEvaluateHappyReceipt(t *testing.T) {
	res, unknown := eval(receiptRow(12, nil))
	r := res[0]
	if r.Status != StatusOK || len(unknown) != 0 || len(r.Problems) != 0 {
		t.Fatalf("expected a clean row: %+v unknown=%v", r, unknown)
	}
	p := r.Parsed
	if p.NetKg != 7250 || p.DurationMin != 28 || p.Shift != 1 || p.TxDate.Format("2006-01-02") != "2026-11-12" {
		t.Errorf("derived values: %+v", p)
	}
	if p.PlateNo != "B 9204 PJA" || p.CategoryID != 1 || *p.OriginID != 30 || *p.RegionID != 20 {
		t.Errorf("resolved values: %+v", p)
	}
	if p.TimeIn.Format(time.RFC3339) != "2026-11-12T14:20:00+07:00" {
		t.Errorf("time in: %v", p.TimeIn)
	}
}

// G-03: a different spelling of a known name is matched automatically; an unknown name becomes a
// problem and an entry in the unknown list, and the admin's mapping resolves it.
func TestEvaluateSpellingAndMapping(t *testing.T) {
	res, unknown := eval(
		receiptRow(12, map[string]string{"kecamatan": "TAMANSARI", "plat kendaraan": "B 1 A"}),
		receiptRow(13, map[string]string{"kecamatan": "Taman  Sarii", "plat kendaraan": "B 2 B"}),
		receiptRow(14, map[string]string{"kecamatan": "Taman  Sarii", "plat kendaraan": "B 3 C"}),
	)
	if res[0].Status != StatusOK || *res[0].Parsed.OriginID != 31 {
		t.Errorf("TAMANSARI must match TAMAN SARI: %+v", res[0])
	}
	if res[1].Status != StatusProblem || res[2].Status != StatusProblem {
		t.Fatalf("the misspelling must be a problem: %+v", res[1])
	}
	if len(unknown) != 1 || unknown[0].Field != "origin" || unknown[0].Count != 2 || unknown[0].Key != "tamansarii" {
		t.Fatalf("one unknown value used twice expected: %+v", unknown)
	}

	mapping := Mapping{"origin": {"tamansarii": ptr(31)}}
	res, unknown = Evaluate(Receipts, []RawRow{receiptRow(13, map[string]string{"kecamatan": "Taman  Sarii"})}, testMasters(), mapping, Options{Now: now})
	if res[0].Status != StatusOK || *res[0].Parsed.OriginID != 31 || len(unknown) != 0 {
		t.Errorf("the mapping must resolve the value: %+v", res[0])
	}
	// Mapping to "nothing" is fine for an optional field but not for a required one.
	res, _ = Evaluate(Receipts, []RawRow{receiptRow(13, map[string]string{"kecamatan": "Taman  Sarii", "wilayah kota": ""})}, testMasters(), Mapping{"origin": {"tamansarii": nil}}, Options{Now: now})
	if res[0].Status != StatusOK || res[0].Parsed.OriginID != nil {
		t.Errorf("optional field mapped to nothing: %+v", res[0])
	}
	res, _ = Evaluate(Receipts, []RawRow{receiptRow(13, map[string]string{"jenis_produk": "Sampah Aneh"})}, testMasters(), Mapping{"category": {"sampahaneh": nil}}, Options{Now: now})
	if res[0].Status != StatusProblem {
		t.Errorf("the required category cannot be left empty: %+v", res[0])
	}
	res, _ = Evaluate(Receipts, []RawRow{receiptRow(13, map[string]string{"kecamatan": "Taman  Sarii"})}, testMasters(), Mapping{"origin": {"tamansarii": ptr(999)}}, Options{Now: now})
	if res[0].Status != StatusProblem {
		t.Errorf("a mapping to a non-existent row must be refused: %+v", res[0])
	}
}

// G-04: the file's Netto and Shift are recomputed; a mismatch is only a warning.
func TestEvaluateWarnsAboutFileFormulas(t *testing.T) {
	res, _ := eval(receiptRow(12, map[string]string{"netto": "7000", "shift": "Shift 3"}))
	r := res[0]
	if r.Status != StatusOK || r.Parsed.NetKg != 7250 || r.Parsed.Shift != 1 {
		t.Fatalf("server values must win: %+v", r)
	}
	var warns []string
	for _, p := range r.Problems {
		if p.Warning {
			warns = append(warns, p.Field)
		}
	}
	if strings.Join(warns, ",") != "net_kg,shift" {
		t.Errorf("want warnings on net_kg and shift, got %v", warns)
	}
	res, _ = eval(receiptRow(12, map[string]string{"netto": "7250", "shift": "1"}))
	if len(res[0].Problems) != 0 {
		t.Errorf("matching file values must not warn: %+v", res[0].Problems)
	}
}

// G-06 and C-12 on the sheet: serial and text dates, a truck leaving after midnight.
func TestEvaluateDatesAndMidnight(t *testing.T) {
	for _, date := range []string{"46338", "12/11/2026", "2026-11-12", "12-Nov-2026"} {
		res, _ := eval(receiptRow(12, map[string]string{"tanggal": date}))
		if res[0].Status != StatusOK || res[0].Parsed.TxDate.Format("2006-01-02") != "2026-11-12" {
			t.Errorf("date %q: %+v", date, res[0])
		}
	}
	res, _ := eval(receiptRow(12, map[string]string{"masuk": "23:50", "keluar": "00:20"}))
	p := res[0].Parsed
	if res[0].Status != StatusOK || p.DurationMin != 30 || p.Shift != 2 || p.TxDate.Day() != 12 || p.TimeOut.Day() != 13 {
		t.Errorf("a truck leaving after midnight: %+v", res[0])
	}
	res, _ = eval(receiptRow(12, map[string]string{"masuk": "0.5972222222222222", "keluar": "0.6166666666666667"}))
	if res[0].Status != StatusOK || res[0].Parsed.DurationMin != 28 {
		t.Errorf("serial fractions as times: %+v", res[0])
	}
}

// G-11 and general row problems.
func TestEvaluateProblems(t *testing.T) {
	cases := []struct {
		name  string
		over  map[string]string
		field string
	}{
		{"exit 22 hours before entry", map[string]string{"masuk": "09:00", "keluar": "07:00"}, "time_out"},
		{"BLACKLIST origin", map[string]string{"kecamatan": "BLACKLIST", "wilayah kota": ""}, "origin"},
		{"origin from another region", map[string]string{"kecamatan": "CAKUNG"}, "origin"},
		{"weights swapped", map[string]string{"berat masuk": "5000", "berat keluar": "9000"}, "weight_out_kg"},
		{"negative weight", map[string]string{"berat masuk": "-5"}, "weight_in_kg"},
		{"typo weight", map[string]string{"berat masuk": "1248000"}, "weight_in_kg"},
		{"fractional weight", map[string]string{"berat masuk": "12480.5"}, "weight_in_kg"},
		{"missing plate", map[string]string{"plat kendaraan": ""}, "plate_no"},
		{"bad date", map[string]string{"tanggal": "besok"}, "tx_date"},
		{"bad time", map[string]string{"masuk": "25:99"}, "time_in"},
		{"missing category", map[string]string{"jenis_produk": ""}, "category"},
		{"future date", map[string]string{"tanggal": "21/11/2026"}, "time_in"},
		{"deactivated category", map[string]string{"jenis_produk": "Lama"}, "category"},
		{"note too long", map[string]string{"keterangan": strings.Repeat("x", 256)}, "note"},
		{"operator too long", map[string]string{"nama petugas in": strings.Repeat("x", 101)}, "operator"},
	}
	for _, c := range cases {
		res, _ := eval(receiptRow(12, c.over))
		got := hardProblems(res[0])
		found := false
		for _, p := range got {
			found = found || p.Field == c.field
		}
		if res[0].Status != StatusProblem || !found || res[0].Parsed != nil {
			t.Errorf("%s: want a problem on %q, got %+v", c.name, c.field, res[0])
		}
	}
	// A problem names the sheet column so the user can find it.
	res, _ := eval(receiptRow(12, map[string]string{"berat masuk": "1248000"}))
	if hardProblems(res[0])[0].Column != "Berat Masuk" {
		t.Errorf("a problem must name its column: %+v", res[0].Problems)
	}
	// Dashes and blanks in optional columns are simply empty.
	res, _ = eval(receiptRow(12, map[string]string{"kecamatan": "-", "wilayah kota": "", "jenis kendaraan": "-"}))
	if res[0].Status != StatusOK || res[0].Parsed.OriginID != nil {
		t.Errorf("a dash in an optional column means empty: %+v", res[0])
	}
}

// G-07, G-08: duplicates inside the file and against what is already stored.
func TestEvaluateDuplicates(t *testing.T) {
	same := receiptRow(12, nil)
	again := receiptRow(13, nil)
	different := receiptRow(14, map[string]string{"berat masuk": "12481"})
	res, _ := eval(same, again, different)
	if res[0].Status != StatusOK || res[1].Status != StatusDuplicate || res[2].Status != StatusOK {
		t.Fatalf("in-file duplicate: %s %s %s", res[0].Status, res[1].Status, res[2].Status)
	}
	if res[1].Parsed != nil {
		t.Error("a duplicate row must not be written")
	}

	first, _ := eval(same)
	existing := map[string]bool{DupKey(first[0].Parsed.TimeIn, first[0].Parsed.PlateNo, first[0].Parsed.WeightInKg, first[0].Parsed.WeightOutKg): true}
	res, _ = Evaluate(Receipts, []RawRow{same, different}, testMasters(), nil, Options{Now: now, Existing: existing})
	if res[0].Status != StatusDuplicate || res[1].Status != StatusOK {
		t.Errorf("re-import against existing rows: %s %s", res[0].Status, res[1].Status)
	}
}

func outputRow(no int, over map[string]string) RawRow {
	cells := map[string]string{
		"tanggal": "46338", "jenis_produk": "Fresh Waste", "plat kendaraan": "B 9047 KIU", "lokasi tujuan": "PT. INDOCEMENT TUNGGAL PRAKARSA",
		"masuk": "12:45", "keluar": "13:19", "berat masuk": "13120", "berat keluar": "31000", "pengemudi": "yahya", "line": "line a",
		"no struk": "101509", "nama ekspenditur": "PT. INDOCEMENT  TUNGGAL PRAKARSA",
	}
	for k, v := range over {
		if v == "" {
			delete(cells, k)
		} else {
			cells[k] = v
		}
	}
	return RawRow{RowNo: no, Cells: cells}
}

func TestEvaluateOutputs(t *testing.T) {
	m := testMasters() // output categories share the Categories slot
	res, _ := Evaluate(Outputs, []RawRow{outputRow(12, nil)}, m, nil, Options{Now: now})
	r := res[0]
	if r.Status != StatusOK || r.Parsed.NetKg != 17880 || *r.Parsed.LocationID != 42 || *r.Parsed.DriverID != 50 || *r.Parsed.LineID != 60 {
		t.Fatalf("output row: %+v", r)
	}
	if r.Parsed.ReceiptNo != "101509" || r.Parsed.ShipperName != "PT. INDOCEMENT TUNGGAL PRAKARSA" {
		t.Errorf("delivery fields: %+v", r.Parsed)
	}
	if r.Parsed.DoorNo != "" || r.Parsed.OriginID != nil {
		t.Error("an output has no door number or origin")
	}
	// Either weight order gives the same net.
	swapped, _ := Evaluate(Outputs, []RawRow{outputRow(12, map[string]string{"berat masuk": "31000", "berat keluar": "13120"})}, m, nil, Options{Now: now})
	if swapped[0].Parsed.NetKg != 17880 {
		t.Errorf("absolute difference expected: %+v", swapped[0])
	}
	// The destination is required for an output.
	res, _ = Evaluate(Outputs, []RawRow{outputRow(12, map[string]string{"lokasi tujuan": ""})}, m, nil, Options{Now: now})
	if res[0].Status != StatusProblem {
		t.Errorf("output without a destination: %+v", res[0])
	}
	// Unknown driver is reported once as a value to map.
	rows := []RawRow{outputRow(12, map[string]string{"pengemudi": "Orang Baru"}), outputRow(13, map[string]string{"pengemudi": "orang  baru", "plat kendaraan": "B 1 A"})}
	res, unknown := Evaluate(Outputs, rows, m, nil, Options{Now: now})
	if res[0].Status != StatusProblem || len(unknown) != 1 || unknown[0].Field != "driver" || unknown[0].Count != 2 {
		t.Errorf("unknown driver: %+v %+v", res, unknown)
	}
}

func TestDateRange(t *testing.T) {
	rows := []RawRow{receiptRow(12, map[string]string{"tanggal": "46338"}), receiptRow(13, map[string]string{"tanggal": "10/11/2026"}), receiptRow(14, map[string]string{"tanggal": "bad"})}
	from, to, ok := DateRange(rows)
	if !ok || from.Format("2006-01-02") != "2026-11-10" || to.Format("2006-01-02") != "2026-11-12" {
		t.Errorf("range %v..%v ok=%v", from, to, ok)
	}
	if _, _, ok := DateRange(nil); ok {
		t.Error("an empty file has no range")
	}
}

func TestManyRowsDoNotDegrade(t *testing.T) {
	rows := make([]RawRow, 5000)
	for i := range rows {
		rows[i] = receiptRow(12+i, map[string]string{"plat kendaraan": fmt.Sprintf("B %d XY", i)})
	}
	start := time.Now()
	res, _ := eval(rows...)
	if time.Since(start) > 3*time.Second {
		t.Errorf("5000 rows took %v", time.Since(start))
	}
	for _, r := range res {
		if r.Status != StatusOK {
			t.Fatalf("row %d: %+v", r.RowNo, r)
		}
	}
}
