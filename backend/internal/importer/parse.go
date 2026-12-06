// Package importer reads the client's Excel template and turns its rows into validated
// transactions. Reading (parse.go), checking against master data (evaluate.go) and the cell parsers
// (values.go) are pure, so they are tested without a database; the HTTP and SQL side lives in the
// handlers package.
package importer

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// Kind selects the sheet and the rules.
type Kind string

const (
	Receipts Kind = "receipts"
	Outputs  Kind = "outputs"
)

const (
	// MaxRows bounds one import so the server cannot run out of memory on a huge file.
	MaxRows = 20000
	// headerSearchRows is how far down the sheet the header row may be (the template has it on row 11).
	headerSearchRows = 40
)

var (
	ErrNoSheet     = errors.New("sheet tidak ditemukan")
	ErrNoHeader    = errors.New("baris judul kolom tidak ditemukan")
	ErrTooManyRows = fmt.Errorf("file berisi lebih dari %d baris data", MaxRows)
)

type spec struct {
	sheet    string
	required []string // normalised header names that must exist
	known    []string // every header we read (others are ignored)
}

var specs = map[Kind]spec{
	Receipts: {
		sheet:    "Penerimaan",
		required: []string{"tanggal", "jenis_produk", "plat kendaraan", "masuk", "keluar", "berat masuk", "berat keluar"},
		known: []string{"bulan", "tanggal", "shift", "jenis_produk", "jenis kendaraan", "plat kendaraan", "no. pintu", "wilayah kota",
			"kecamatan", "masuk", "keluar", "durasi", "berat masuk", "berat keluar", "netto", "keterangan", "lokasi tujuan",
			"nama petugas in", "nama petugas out"},
	},
	Outputs: {
		sheet:    "Hasil Produksi & Pengiriman",
		required: []string{"tanggal", "jenis_produk", "plat kendaraan", "lokasi tujuan", "masuk", "keluar", "berat masuk", "berat keluar"},
		known: []string{"bulan", "tanggal", "shift", "jenis_produk", "plat kendaraan", "pengemudi", "lokasi tujuan", "masuk", "keluar",
			"durasi", "berat masuk", "berat keluar", "netto", "line", "nama petugas in", "nama petugas out", "no struk", "nama ekspenditur"},
	},
}

// SheetName is the sheet the client's template uses for a kind.
func SheetName(k Kind) string { return specs[k].sheet }

// RawRow is one data row exactly as read: header name (normalised) to cell text.
type RawRow struct {
	RowNo int               `json:"row_no"`
	Cells map[string]string `json:"cells"`
}

func normHeader(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// Parse reads the data rows of the template sheet for `kind`. The header row is found by name (it
// is row 11 in the client's template, below two title rows), and columns are matched by header
// name, never by letter, so reordered or extra columns do not matter. Rows with none of the key
// cells filled are skipped: the template carries tens of thousands of formatted empty rows.
func Parse(r io.Reader, kind Kind) ([]RawRow, error) {
	sp, ok := specs[kind]
	if !ok {
		return nil, fmt.Errorf("jenis impor tidak dikenal: %s", kind)
	}
	f, err := excelize.OpenReader(r)
	if err != nil {
		return nil, fmt.Errorf("file bukan Excel .xlsx yang valid")
	}
	defer f.Close()

	found := false
	for _, name := range f.GetSheetList() {
		if name == sp.sheet {
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: %q", ErrNoSheet, sp.sheet)
	}

	rows, err := f.Rows(sp.sheet)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	known := map[string]bool{}
	for _, h := range sp.known {
		known[h] = true
	}
	var (
		colName  = map[int]string{} // column index -> normalised header
		out      []RawRow
		rowNo    int
		haveHead bool
	)
	for rows.Next() {
		rowNo++
		cols, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return nil, err
		}
		if !haveHead {
			if rowNo > headerSearchRows {
				return nil, ErrNoHeader
			}
			names := map[int]string{}
			present := map[string]bool{}
			for i, c := range cols {
				if n := normHeader(c); n != "" {
					names[i] = n
					present[n] = true
				}
			}
			all := true
			for _, req := range sp.required {
				all = all && present[req]
			}
			if all {
				for i, n := range names {
					if known[n] {
						colName[i] = n
					}
				}
				haveHead = true
			}
			continue
		}

		cells := map[string]string{}
		for i, c := range cols {
			if n, ok := colName[i]; ok && strings.TrimSpace(c) != "" {
				cells[n] = strings.TrimSpace(c)
			}
		}
		if isBlank(kind, cells) {
			continue
		}
		if len(out) >= MaxRows {
			return nil, ErrTooManyRows
		}
		out = append(out, RawRow{RowNo: rowNo, Cells: cells})
	}
	if err := rows.Error(); err != nil {
		return nil, err
	}
	if !haveHead {
		return nil, ErrNoHeader
	}
	return out, nil
}

// isBlank says whether a row carries no data: none of date, plate and weights is filled. Formula
// cells such as "Bulan" or "Durasi" can be non-empty on rows that are otherwise empty.
func isBlank(_ Kind, cells map[string]string) bool {
	for _, k := range []string{"tanggal", "plat kendaraan", "berat masuk", "berat keluar", "masuk", "keluar"} {
		if cells[k] != "" {
			return false
		}
	}
	return true
}
