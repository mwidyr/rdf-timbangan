package handlers

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/timeutil"
	"timbangan/internal/weighing"
)

// ReportsHandler serves the three category reports of docs/07: Penerimaan (per receipt category,
// split by region and origin), Hasil Produksi (per production category, by line and shift) and
// Pengiriman (per offtaker, by product and shift). Every report filters the same tables with the
// same date and shift conditions as the dashboard, so the totals agree for the same filters.
type ReportsHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type reportSpec struct {
	Title      string
	GroupLabel string
	Columns    [2]string
	// from/select/order are SQL fragments; groupExpr, d1Expr and d2Expr are the grouping columns.
	from, groupExpr, d1Expr, d2Expr string
	// base are conditions that define the report (e.g. "outputs that go to an offtaker").
	base []string
	// params maps a query parameter to the condition it adds.
	params []reportParam
}

type reportParam struct{ name, cond string }

var reportSpecs = map[string]reportSpec{
	"penerimaan": {
		Title: "Laporan Penerimaan Sampah", GroupLabel: "Kategori", Columns: [2]string{"Wilayah", "Asal / Kecamatan"},
		from: `receipts t JOIN receipt_categories rc ON rc.id = t.category_id
		       LEFT JOIN regions rg ON rg.id = t.region_id LEFT JOIN origins o ON o.id = t.origin_id`,
		groupExpr: "rc.name", d1Expr: "COALESCE(rg.name, '(tanpa wilayah)')", d2Expr: "COALESCE(o.name, '(tanpa asal)')",
		params: []reportParam{{"category_id", "t.category_id = ?"}, {"region_id", "t.region_id = ?"}, {"origin_id", "t.origin_id = ?"}},
	},
	"produksi": {
		Title: "Laporan Hasil Produksi", GroupLabel: "Kategori", Columns: [2]string{"Line", "Shift"},
		from: `outputs t JOIN output_categories oc ON oc.id = t.category_id JOIN locations l ON l.id = t.location_id
		       LEFT JOIN production_lines pl ON pl.id = t.line_id`,
		groupExpr: "oc.name", d1Expr: "COALESCE(pl.name, '-')", d2Expr: "'Shift ' || t.shift::text",
		base:   []string{"NOT l.is_offtaker"},
		params: []reportParam{{"category_id", "t.category_id = ?"}, {"line_id", "t.line_id = ?"}},
	},
	"pengiriman": {
		Title: "Laporan Pengiriman", GroupLabel: "Offtaker", Columns: [2]string{"Produk", "Shift"},
		from:      `outputs t JOIN output_categories oc ON oc.id = t.category_id JOIN locations l ON l.id = t.location_id`,
		groupExpr: "l.name", d1Expr: "oc.name", d2Expr: "'Shift ' || t.shift::text",
		base:   []string{"l.is_offtaker"},
		params: []reportParam{{"category_id", "t.category_id = ?"}, {"offtaker_id", "t.location_id = ?"}},
	},
}

type ReportRow struct {
	D1     string  `json:"d1"`
	D2     string  `json:"d2"`
	Trips  int64   `json:"trips"`
	NetKg  int64   `json:"net_kg"`
	PctTot float64 `json:"pct"`
}

type ReportGroup struct {
	Name   string      `json:"name"`
	Trips  int64       `json:"trips"`
	NetKg  int64       `json:"net_kg"`
	PctTot float64     `json:"pct"`
	Rows   []ReportRow `json:"rows"`
}

type ReportResponse struct {
	Kind       string        `json:"kind"`
	Title      string        `json:"title"`
	GroupLabel string        `json:"group_label"`
	Columns    [2]string     `json:"columns"`
	DateFrom   string        `json:"date_from"`
	DateTo     string        `json:"date_to"`
	Groups     []ReportGroup `json:"groups"`
	Trips      int64         `json:"trips"`
	NetKg      int64         `json:"net_kg"`
}

// pct is part/whole in percent with two decimals; 0 when the whole is 0.
func pct(part, whole int64) float64 {
	if whole == 0 {
		return 0
	}
	return math.Round(float64(part)*10000/float64(whole)) / 100
}

func (h *ReportsHandler) build(ctx context.Context, r *http.Request) (ReportResponse, error) {
	kind := chiParam(r, "kind")
	spec, ok := reportSpecs[kind]
	if !ok {
		return ReportResponse{}, &weighing.Problem{Field: "kind", Message: "jenis laporan harus penerimaan, produksi, atau pengiriman"}
	}
	today := timeutil.DateOf(clock(h.Now)).Format("2006-01-02")
	from, to := today, today
	if v, ok, err := dateParam(r, "date_from"); err != nil {
		return ReportResponse{}, err
	} else if ok {
		from = v
	}
	if v, ok, err := dateParam(r, "date_to"); err != nil {
		return ReportResponse{}, err
	} else if ok {
		to = v
	}
	if to < from {
		return ReportResponse{}, &weighing.Problem{Field: "date_to", Message: "tanggal akhir tidak boleh sebelum tanggal awal"}
	}
	var f filter
	f.add("t.tx_date >= ?::date", from)
	f.add("t.tx_date <= ?::date", to)
	f.conds = append(f.conds, spec.base...)
	if v, ok, err := intParam(r, "shift"); err != nil {
		return ReportResponse{}, err
	} else if ok {
		if v < 1 || v > 3 {
			return ReportResponse{}, &weighing.Problem{Field: "shift", Message: "shift harus 1, 2, atau 3"}
		}
		f.add("t.shift = ?", v)
	}
	for _, p := range spec.params {
		if v, ok, err := intParam(r, p.name); err != nil {
			return ReportResponse{}, err
		} else if ok {
			f.add(p.cond, v)
		}
	}

	rows, err := h.Pool.Query(ctx, "SELECT "+spec.groupExpr+", "+spec.d1Expr+", "+spec.d2Expr+", count(*), COALESCE(sum(t.net_kg), 0) FROM "+
		spec.from+f.where()+" GROUP BY 1, 2, 3 ORDER BY 1, 2, 3", f.args...)
	if err != nil {
		return ReportResponse{}, err
	}
	defer rows.Close()
	resp := ReportResponse{Kind: kind, Title: spec.Title, GroupLabel: spec.GroupLabel, Columns: spec.Columns, DateFrom: from, DateTo: to, Groups: []ReportGroup{}}
	for rows.Next() {
		var group string
		var row ReportRow
		if err := rows.Scan(&group, &row.D1, &row.D2, &row.Trips, &row.NetKg); err != nil {
			return ReportResponse{}, err
		}
		if n := len(resp.Groups); n == 0 || resp.Groups[n-1].Name != group {
			resp.Groups = append(resp.Groups, ReportGroup{Name: group, Rows: []ReportRow{}})
		}
		g := &resp.Groups[len(resp.Groups)-1]
		g.Rows = append(g.Rows, row)
		g.Trips += row.Trips
		g.NetKg += row.NetKg
		resp.Trips += row.Trips
		resp.NetKg += row.NetKg
	}
	if err := rows.Err(); err != nil {
		return ReportResponse{}, err
	}
	for gi := range resp.Groups {
		g := &resp.Groups[gi]
		g.PctTot = pct(g.NetKg, resp.NetKg)
		for ri := range g.Rows {
			g.Rows[ri].PctTot = pct(g.Rows[ri].NetKg, resp.NetKg)
		}
	}
	return resp, nil
}

func (h *ReportsHandler) fail(w http.ResponseWriter, err error) {
	if writeProblem(w, err) {
		return
	}
	httpx.Error(w, http.StatusInternalServerError, "could not build the report")
}

func (h *ReportsHandler) Get(w http.ResponseWriter, r *http.Request) {
	resp, err := h.build(r.Context(), r)
	if err != nil {
		h.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// Export writes the same report as Excel: detail rows, a subtotal per group and a grand total.
func (h *ReportsHandler) Export(w http.ResponseWriter, r *http.Request) {
	resp, err := h.build(r.Context(), r)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !auditExport(r.Context(), w, h.Pool, r, "report_"+resp.Kind, len(resp.Groups)) {
		return
	}
	s, err := newSheet(resp.Title, []string{resp.GroupLabel, resp.Columns[0], resp.Columns[1], "Ritase", "Tonase (kg)", "Tonase (ton)", "% terhadap total"},
		[]float64{24, 22, 24, 10, 14, 14, 16})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not export")
		return
	}
	defer s.close()
	add := func(vals ...any) bool {
		if err := s.add(vals...); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not export")
			return false
		}
		return true
	}
	period := "Periode " + dmy(resp.DateFrom) + " s/d " + dmy(resp.DateTo)
	nameShift := ""
	if sh := r.URL.Query().Get("shift"); sh != "" {
		period += " - " + shiftLabels[sh]
		nameShift = "_shift-" + sh
	}
	if !add(period) {
		return
	}
	for _, g := range resp.Groups {
		for _, row := range g.Rows {
			if !add(g.Name, row.D1, row.D2, row.Trips, xKg(row.NetKg), xTon(float64(row.NetKg)/1000), xPct(row.PctTot)) {
				return
			}
		}
		if !add("Subtotal "+g.Name, "", "", g.Trips, xKg(g.NetKg), xTon(float64(g.NetKg)/1000), xPct(g.PctTot)) {
			return
		}
	}
	if !add("TOTAL", "", "", resp.Trips, xKg(resp.NetKg), xTon(float64(resp.NetKg)/1000), xPct(100)) {
		return
	}
	_ = s.send(w, "laporan-"+resp.Kind+"-"+resp.DateFrom+"_sd_"+resp.DateTo+nameShift+".xlsx")
}

var shiftLabels = map[string]string{"1": "Shift 1 (08-16)", "2": "Shift 2 (16-24)", "3": "Shift 3 (00-08)"}

// dmy shows a YYYY-MM-DD date as dd/mm/yyyy, the format the app uses everywhere.
func dmy(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.Format("02/01/2006")
}

// xPct is a percentage shown as a plain number with two decimals.
type xPct float64
