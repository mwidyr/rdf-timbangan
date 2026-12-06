package handlers

import (
	"net/http"
	"time"

	"github.com/xuri/excelize/v2"

	"timbangan/internal/timeutil"
)

// sheet writes one Excel sheet row by row with excelize's stream writer, so a large export never
// holds the whole table in memory. Dates and times are written as real Excel dates (not text) and
// weights as numbers; the column titles say kg or ton.
type sheet struct {
	f                                     *excelize.File
	sw                                    *excelize.StreamWriter
	row                                   int
	head, dateSt, dateTimeSt, kgSt, tonSt int
}

func newSheet(name string, headers []string, widths []float64) (*sheet, error) {
	f := excelize.NewFile()
	idx, err := f.NewSheet(name)
	if err != nil {
		return nil, err
	}
	f.SetActiveSheet(idx)
	_ = f.DeleteSheet("Sheet1")
	sw, err := f.NewStreamWriter(name)
	if err != nil {
		return nil, err
	}
	s := &sheet{f: f, sw: sw, row: 1}
	mk := func(st *excelize.Style) int {
		id, _ := f.NewStyle(st)
		return id
	}
	s.head = mk(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E5E7EB"}, Pattern: 1}})
	s.dateSt = mk(&excelize.Style{NumFmt: 14, CustomNumFmt: strp("dd/mm/yyyy")})
	s.dateTimeSt = mk(&excelize.Style{CustomNumFmt: strp("dd/mm/yyyy hh:mm:ss")})
	s.kgSt = mk(&excelize.Style{CustomNumFmt: strp("#,##0")})
	s.tonSt = mk(&excelize.Style{CustomNumFmt: strp("#,##0.00")})
	// Keep the column titles in view while scrolling a long export.
	if err := sw.SetPanes(&excelize.Panes{Freeze: true, Split: false, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
		Selection: []excelize.Selection{{SQRef: "A2", ActiveCell: "A2", Pane: "bottomLeft"}}}); err != nil {
		return nil, err
	}
	for i, wd := range widths {
		if err := sw.SetColWidth(i+1, i+1, wd); err != nil {
			return nil, err
		}
	}
	cells := make([]any, len(headers))
	for i, h := range headers {
		cells[i] = excelize.Cell{Value: h, StyleID: s.head}
	}
	if err := s.put(cells); err != nil {
		return nil, err
	}
	return s, nil
}

func strp(s string) *string { return &s }

func (s *sheet) put(cells []any) error {
	ref, err := excelize.CoordinatesToCellName(1, s.row)
	if err != nil {
		return err
	}
	s.row++
	return s.sw.SetRow(ref, cells)
}

// Cell kinds for add().
type (
	xDate     time.Time // a calendar date
	xDateTime time.Time // date and time
	xKg       int64
	xTon      float64
)

// add appends a data row. Supported values: string, int, int64, float64, nil, xDate, xDateTime, xKg, xTon.
func (s *sheet) add(vals ...any) error {
	cells := make([]any, len(vals))
	for i, v := range vals {
		switch x := v.(type) {
		case xDate:
			d := time.Time(x)
			cells[i] = excelize.Cell{Value: time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC), StyleID: s.dateSt}
		case xDateTime:
			cells[i] = excelize.Cell{Value: wall(time.Time(x)), StyleID: s.dateTimeSt}
		case xKg:
			cells[i] = excelize.Cell{Value: int64(x), StyleID: s.kgSt}
		case xTon:
			cells[i] = excelize.Cell{Value: float64(x), StyleID: s.tonSt}
		case xPct:
			cells[i] = excelize.Cell{Value: float64(x), StyleID: s.tonSt}
		default:
			cells[i] = v
		}
	}
	return s.put(cells)
}

// wall turns a moment into a zone-less time showing the plant's wall clock, which is what Excel stores.
func wall(t time.Time) time.Time {
	t = t.In(timeutil.Location)
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC)
}

// send finishes the sheet and writes the file as the response.
func (s *sheet) send(w http.ResponseWriter, filename string) error {
	if err := s.sw.Flush(); err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	return s.f.Write(w)
}

func (s *sheet) close() { _ = s.f.Close() }

func parseDate(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

// exportStamp names export files by the date range (or today) so several downloads stay apart.
func exportStamp(r *http.Request, now func() time.Time) string {
	q := r.URL.Query()
	from, to := q.Get("date_from"), q.Get("date_to")
	switch {
	case from != "" && to != "":
		return from + "_sd_" + to
	case from != "":
		return "sejak-" + from
	case to != "":
		return "sampai-" + to
	}
	// No period chosen: the date and time of the export keep repeated downloads apart.
	return clock(now).In(timeutil.Location).Format("2006-01-02_1504")
}
