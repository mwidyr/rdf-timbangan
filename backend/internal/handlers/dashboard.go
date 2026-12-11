package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/auth"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/targets"
	"timbangan/internal/timeutil"
)

// DashboardHandler serves Beranda and Monitoring from one aggregate query set, so every card, table
// and chart reads the same numbers for the same filters (docs/11-end-to-end-flow.md, section 5).
//
// Definitions (documented as assumptions until the client answers Q11-Q14):
//   - Fresh Waste     = receipts whose category is named "Fresh Waste".
//   - Sampah Masuk    = receipts whose category has counts_as_waste_in set (master data).
//   - RDF MSW / LFW   = outputs of category "RDF MSW" / "RDF LFW" that do NOT go to an offtaker.
//   - RDF Terkirim    = every output whose destination is an offtaker.
//   - Efisiensi       = (RDF MSW + RDF LFW) / Sampah Masuk x 100; null when nothing was received.
//   - Sampah Lama LFW = outputs of category "BAHAN BAKU LFW" (the landfill-mining feed), not to an offtaker.
//   - Residu          = outputs whose category flow is "residue", not to an offtaker.
//   - Plant filter    = categories carry plant msw / lfw / umum; "gabungan" applies no filter and
//     "umum" categories only ever show there (docs/12, open question Q19). Under plant=lfw the
//     efficiency divides by Sampah Lama LFW, since LFW has no receipt category (Q11).
type DashboardHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

// Agg is a tonnage (kg, converted by the UI) and a trip count.
type Agg struct {
	NetKg int64 `json:"net_kg"`
	Trips int64 `json:"trips"`
}

func (a *Agg) add(kg, trips int64) { a.NetKg += kg; a.Trips += trips }

// Figures are the numbers the cards and the shift table show.
type Figures struct {
	FreshWaste Agg `json:"fresh_waste"`
	WasteIn    Agg `json:"waste_in"`
	RDFMSW     Agg `json:"rdf_msw"`
	RDFLFW     Agg `json:"rdf_lfw"`
	Delivered  Agg `json:"delivered"`
	LFWFeed    Agg `json:"lfw_feed"`
	Residue    Agg `json:"residue"`
	// Receipts and Outputs count every trip, whatever the category (vehicles in, vehicles weighed).
	Receipts Agg `json:"receipts"`
	Outputs  Agg `json:"outputs"`
}

// PlantBlock is the Bahan Baku / Residu / Hasil Produksi trio the Beranda shows per plant.
// Bahan Baku MSW is the waste received from the regions (Fresh Waste and TPS 3R, which the client
// counts as MSW feed); Bahan Baku LFW is the "BAHAN BAKU LFW" output category.
type PlantBlock struct {
	RawMaterial Agg `json:"raw_material"`
	Residue     Agg `json:"residue"`
	RDF         Agg `json:"rdf"`
}

type PlantBlocks struct {
	MSW PlantBlock `json:"msw"`
	LFW PlantBlock `json:"lfw"`
}

type ShiftFigures struct {
	Shift int `json:"shift"`
	Figures
}

type TrendPoint struct {
	Bucket string `json:"bucket"`
	Series string `json:"series"`
	Agg
}

type RegionRow struct {
	Region string `json:"region"`
	Origin string `json:"origin"`
	Agg
}

type OutputRow struct {
	Flow     string `json:"flow"`
	Category string `json:"category"`
	Agg
}

// DriverRow is one internal driver's trips in the period (the driver KPI).
type DriverRow struct {
	Driver string `json:"driver"`
	Agg
}

type OfftakerRow struct {
	Offtaker string `json:"offtaker"`
	Product  string `json:"product"`
	Agg
}

type DashboardResponse struct {
	Period struct {
		DateFrom    string `json:"date_from"`
		DateTo      string `json:"date_to"`
		Granularity string `json:"granularity"`
	} `json:"period"`
	Plant string `json:"plant"`
	// Plants splits the same filtered data per plant, so the Gabungan tab can show both blocks from one call.
	Plants PlantBlocks    `json:"plants"`
	Totals Figures        `json:"totals"`
	Shifts []ShiftFigures `json:"shifts"`
	// EfficiencyPct is nil when no waste was received in the period (no division by zero).
	EfficiencyPct *float64 `json:"efficiency_pct"`
	// OperatingDays counts calendar days that have at least one transaction in the period.
	OperatingDays int `json:"operating_days"`
	Trends        struct {
		Receipts   []TrendPoint `json:"receipts"`
		Production []TrendPoint `json:"production"`
		Deliveries []TrendPoint `json:"deliveries"`
	} `json:"trends"`
	ByRegion     []RegionRow   `json:"by_region"`
	ProductionBy []OutputRow   `json:"production_by_category"`
	ByOfftaker   []OfftakerRow `json:"deliveries_by_offtaker"`
	// ByDriver: only drivers marked internal in master data, ranked by trips (ritase).
	ByDriver []DriverRow `json:"by_driver"`
	// Targets for the chosen period (monthly ones prorated). A null field means "not set": the UI
	// then says "target belum diatur" instead of 0%.
	Targets targets.Values `json:"targets"`
	// Stock per storage location at date_to, and its total ("sisa stok").
	Stock        []StockRow `json:"stock"`
	StockTotalKg int64      `json:"stock_total_kg"`
	// Latest weighings are left out for the Pelihat role, which has no access to transaction data.
	Latest []WeighingDTO `json:"latest"`
}

var granularities = map[string]bool{"day": true, "week": true, "month": true, "year": true}

func (h *DashboardHandler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	today := timeutil.DateOf(clock(h.Now)).Format("2006-01-02")

	gran := r.URL.Query().Get("granularity")
	if gran == "" {
		gran = "day"
	}
	if !granularities[gran] {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "granularity", "granularity harus day, week, month, atau year")
		return
	}
	from, to := today, today
	if v, ok, err := dateParam(r, "date_from"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		from = v
	}
	if v, ok, err := dateParam(r, "date_to"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		to = v
	}
	if to < from {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "date_to", "tanggal akhir tidak boleh sebelum tanggal awal")
		return
	}

	// Date and shift apply to both sides; the other filters only to the side they describe.
	var common filter
	common.add("t.tx_date >= ?::date", from)
	common.add("t.tx_date <= ?::date", to)
	if v, ok, err := intParam(r, "shift"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		if v < 1 || v > 3 {
			httpx.FieldError(w, http.StatusUnprocessableEntity, "shift", "shift harus 1, 2, atau 3")
			return
		}
		common.add("t.shift = ?", v)
	}
	plant := r.URL.Query().Get("plant")
	if plant == "" {
		plant = "gabungan"
	}
	if plant != "gabungan" && plant != "msw" && plant != "lfw" {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "plant", "plant harus msw, lfw, atau gabungan")
		return
	}
	fr, fo := common.clone(), common.clone()
	if plant != "gabungan" {
		fr.add("rc.plant = ?", plant)
		fo.add("oc.plant = ?", plant)
	}
	for _, p := range []struct {
		name, cond string
		dst        *filter
	}{
		{"receipt_category_id", "t.category_id = ?", &fr},
		{"region_id", "t.region_id = ?", &fr},
		{"origin_id", "t.origin_id = ?", &fr},
		{"offtaker_id", "t.location_id = ?", &fo},
		{"line_id", "t.line_id = ?", &fo},
	} {
		if v, ok, err := intParam(r, p.name); err != nil {
			writeProblem(w, err)
			return
		} else if ok {
			p.dst.add(p.cond, v)
		}
	}

	var resp DashboardResponse
	resp.Period.DateFrom, resp.Period.DateTo, resp.Period.Granularity = from, to, gran
	resp.Plant = plant
	byShift := map[int]*ShiftFigures{1: {Shift: 1}, 2: {Shift: 2}, 3: {Shift: 3}}

	fail := func(err error) {
		httpx.Error(w, http.StatusInternalServerError, "could not load the dashboard")
	}

	// 1. Receipts per shift and category.
	rows, err := h.Pool.Query(ctx, `
		SELECT t.shift, rc.name, rc.counts_as_waste_in, rc.plant, count(*), COALESCE(sum(t.net_kg), 0)
		FROM receipts t JOIN receipt_categories rc ON rc.id = t.category_id`+fr.where()+` GROUP BY 1, 2, 3, 4`, fr.args...)
	if err != nil {
		fail(err)
		return
	}
	for rows.Next() {
		var shift int
		var name, catPlant string
		var wasteIn bool
		var trips, kg int64
		if err := rows.Scan(&shift, &name, &wasteIn, &catPlant, &trips, &kg); err != nil {
			rows.Close()
			fail(err)
			return
		}
		s := byShift[shift]
		s.Receipts.add(kg, trips)
		if wasteIn {
			s.WasteIn.add(kg, trips)
			if catPlant == "msw" {
				resp.Plants.MSW.RawMaterial.add(kg, trips)
			}
		}
		if strings.EqualFold(name, "Fresh Waste") {
			s.FreshWaste.add(kg, trips)
		}
	}
	rows.Close()

	// 2. Outputs per shift, category and destination kind.
	rows, err = h.Pool.Query(ctx, `
		SELECT t.shift, oc.name, oc.flow, oc.plant, l.is_offtaker, count(*), COALESCE(sum(t.net_kg), 0)
		FROM outputs t JOIN output_categories oc ON oc.id = t.category_id JOIN locations l ON l.id = t.location_id`+fo.where()+` GROUP BY 1, 2, 3, 4, 5`, fo.args...)
	if err != nil {
		fail(err)
		return
	}
	prod := map[string]*OutputRow{}
	var prodOrder []string
	for rows.Next() {
		var shift int
		var name, flow, catPlant string
		var offtaker bool
		var trips, kg int64
		if err := rows.Scan(&shift, &name, &flow, &catPlant, &offtaker, &trips, &kg); err != nil {
			rows.Close()
			fail(err)
			return
		}
		s := byShift[shift]
		s.Outputs.add(kg, trips)
		if offtaker {
			s.Delivered.add(kg, trips)
			continue
		}
		block := map[string]*PlantBlock{"msw": &resp.Plants.MSW, "lfw": &resp.Plants.LFW}[catPlant]
		if flow == "residue" {
			s.Residue.add(kg, trips)
			if block != nil {
				block.Residue.add(kg, trips)
			}
		}
		switch {
		case strings.EqualFold(name, "BAHAN BAKU LFW"):
			s.LFWFeed.add(kg, trips)
			resp.Plants.LFW.RawMaterial.add(kg, trips)
		case strings.EqualFold(name, "RDF MSW"):
			s.RDFMSW.add(kg, trips)
			resp.Plants.MSW.RDF.add(kg, trips)
		case strings.EqualFold(name, "RDF LFW"):
			s.RDFLFW.add(kg, trips)
			resp.Plants.LFW.RDF.add(kg, trips)
		}
		key := flow + "|" + name
		if prod[key] == nil {
			prod[key] = &OutputRow{Flow: flow, Category: name}
			prodOrder = append(prodOrder, key)
		}
		prod[key].add(kg, trips)
	}
	rows.Close()

	for _, n := range []int{1, 2, 3} {
		s := byShift[n]
		resp.Shifts = append(resp.Shifts, *s)
		t := &resp.Totals
		t.FreshWaste.add(s.FreshWaste.NetKg, s.FreshWaste.Trips)
		t.WasteIn.add(s.WasteIn.NetKg, s.WasteIn.Trips)
		t.RDFMSW.add(s.RDFMSW.NetKg, s.RDFMSW.Trips)
		t.RDFLFW.add(s.RDFLFW.NetKg, s.RDFLFW.Trips)
		t.Delivered.add(s.Delivered.NetKg, s.Delivered.Trips)
		t.LFWFeed.add(s.LFWFeed.NetKg, s.LFWFeed.Trips)
		t.Residue.add(s.Residue.NetKg, s.Residue.Trips)
		t.Receipts.add(s.Receipts.NetKg, s.Receipts.Trips)
		t.Outputs.add(s.Outputs.NetKg, s.Outputs.Trips)
	}
	denominator := resp.Totals.WasteIn.NetKg
	if plant == "lfw" {
		denominator = resp.Totals.LFWFeed.NetKg
	}
	if denominator > 0 {
		pct := float64(resp.Totals.RDFMSW.NetKg+resp.Totals.RDFLFW.NetKg) / float64(denominator) * 100
		resp.EfficiencyPct = &pct
	}
	resp.ProductionBy = []OutputRow{}
	for _, k := range prodOrder {
		resp.ProductionBy = append(resp.ProductionBy, *prod[k])
	}

	bucket := "to_char(date_trunc('" + gran + "', t.tx_date), 'YYYY-MM-DD')"

	// 3. Trends. Receipts: one series per waste-in category (MSW/LFW split waits for Q11).
	resp.Trends.Receipts, err = h.trend(ctx, `SELECT `+bucket+`, rc.name, count(*), COALESCE(sum(t.net_kg), 0)
		FROM receipts t JOIN receipt_categories rc ON rc.id = t.category_id`+
		withCond(fr, "rc.counts_as_waste_in")+` GROUP BY 1, 2 ORDER BY 1, 2`, fr.args)
	if err != nil {
		fail(err)
		return
	}
	resp.Trends.Production, err = h.trend(ctx, `SELECT `+bucket+`, oc.name, count(*), COALESCE(sum(t.net_kg), 0)
		FROM outputs t JOIN output_categories oc ON oc.id = t.category_id JOIN locations l ON l.id = t.location_id`+
		withCond(fo, "NOT l.is_offtaker AND oc.name IN ('RDF MSW', 'RDF LFW')")+` GROUP BY 1, 2 ORDER BY 1, 2`, fo.args)
	if err != nil {
		fail(err)
		return
	}
	resp.Trends.Deliveries, err = h.trend(ctx, `SELECT `+bucket+`, l.name, count(*), COALESCE(sum(t.net_kg), 0)
		FROM outputs t JOIN locations l ON l.id = t.location_id JOIN output_categories oc ON oc.id = t.category_id`+
		withCond(fo, "l.is_offtaker")+` GROUP BY 1, 2 ORDER BY 1, 2`, fo.args)
	if err != nil {
		fail(err)
		return
	}

	// 4. Fresh Waste per region and origin.
	resp.ByRegion = []RegionRow{}
	rows, err = h.Pool.Query(ctx, `SELECT COALESCE(g.name, '(tanpa wilayah)'), COALESCE(o.name, '(tanpa asal)'), count(*), COALESCE(sum(t.net_kg), 0)
		FROM receipts t JOIN receipt_categories rc ON rc.id = t.category_id
		LEFT JOIN regions g ON g.id = t.region_id LEFT JOIN origins o ON o.id = t.origin_id`+
		withCond(fr, "lower(rc.name) = 'fresh waste'")+` GROUP BY 1, 2 ORDER BY 1, 4 DESC, 2`, fr.args...)
	if err != nil {
		fail(err)
		return
	}
	for rows.Next() {
		var x RegionRow
		if err := rows.Scan(&x.Region, &x.Origin, &x.Trips, &x.NetKg); err != nil {
			rows.Close()
			fail(err)
			return
		}
		resp.ByRegion = append(resp.ByRegion, x)
	}
	rows.Close()

	// 5. Deliveries per offtaker and product.
	resp.ByOfftaker = []OfftakerRow{}
	rows, err = h.Pool.Query(ctx, `SELECT l.name, oc.name, count(*), COALESCE(sum(t.net_kg), 0)
		FROM outputs t JOIN locations l ON l.id = t.location_id JOIN output_categories oc ON oc.id = t.category_id`+
		withCond(fo, "l.is_offtaker")+` GROUP BY 1, 2 ORDER BY 1, 4 DESC, 2`, fo.args...)
	if err != nil {
		fail(err)
		return
	}
	for rows.Next() {
		var x OfftakerRow
		if err := rows.Scan(&x.Offtaker, &x.Product, &x.Trips, &x.NetKg); err != nil {
			rows.Close()
			fail(err)
			return
		}
		resp.ByOfftaker = append(resp.ByOfftaker, x)
	}
	rows.Close()

	// 5b. Driver KPI: trips of internal drivers on every output of the period (production and
	// delivery alike; open question Q17 asks the client whether deliveries alone are meant).
	resp.ByDriver = []DriverRow{}
	rows, err = h.Pool.Query(ctx, `SELECT d.name, count(*), COALESCE(sum(t.net_kg), 0)
		FROM outputs t JOIN drivers d ON d.id = t.driver_id JOIN output_categories oc ON oc.id = t.category_id`+
		withCond(fo, "d.is_internal")+` GROUP BY d.id, d.name ORDER BY 2 DESC, 1`, fo.args...)
	if err != nil {
		fail(err)
		return
	}
	for rows.Next() {
		var x DriverRow
		if err := rows.Scan(&x.Driver, &x.Trips, &x.NetKg); err != nil {
			rows.Close()
			fail(err)
			return
		}
		resp.ByDriver = append(resp.ByDriver, x)
	}
	rows.Close()

	// 6. Operating days: days with any transaction in the date range (shift and other filters ignored).
	if err := h.Pool.QueryRow(ctx, `SELECT count(DISTINCT d) FROM (
			SELECT tx_date AS d FROM receipts WHERE tx_date BETWEEN $1::date AND $2::date
			UNION ALL SELECT tx_date FROM outputs WHERE tx_date BETWEEN $1::date AND $2::date) x`, from, to).Scan(&resp.OperatingDays); err != nil {
		fail(err)
		return
	}

	// 6b. Targets and stock.
	months, err := loadTargets(ctx, h.Pool)
	if err != nil {
		fail(err)
		return
	}
	fromT, _ := time.Parse("2006-01-02", from)
	toT, _ := time.Parse("2006-01-02", to)
	resp.Targets = targets.ForRange(months, fromT, toT)
	if resp.Stock, err = stockAt(r, h.Pool, to); err != nil {
		fail(err)
		return
	}
	for _, s := range resp.Stock {
		resp.StockTotalKg += s.StockKg
	}

	// 7. Latest weighings, not for Pelihat.
	if actor := middleware.CurrentUser(ctx); actor != nil && actor.Role != auth.RoleViewer {
		resp.Latest, err = latestWeighings(ctx, h.Pool, 10)
		if err != nil {
			fail(err)
			return
		}
	}
	if resp.Latest == nil {
		resp.Latest = []WeighingDTO{}
	}
	httpx.JSON(w, http.StatusOK, resp)
}

func (h *DashboardHandler) trend(ctx context.Context, sql string, args []any) ([]TrendPoint, error) {
	rows, err := h.Pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrendPoint{}
	for rows.Next() {
		var p TrendPoint
		if err := rows.Scan(&p.Bucket, &p.Series, &p.Trips, &p.NetKg); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func latestWeighings(ctx context.Context, q querier, n int) ([]WeighingDTO, error) {
	rows, err := q.Query(ctx, `SELECT t.kind, t.id, to_char(t.tx_date, 'YYYY-MM-DD'), t.shift, t.time_in, t.time_out, t.category, t.plate_no, t.place,
		t.weight_in_kg, t.weight_out_kg, t.net_kg, t.operator_in, t.verification_status
		FROM (`+weighingUnion+`) t ORDER BY t.time_in DESC, t.id DESC LIMIT $1`, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WeighingDTO{}
	for rows.Next() {
		var d WeighingDTO
		if err := rows.Scan(&d.Kind, &d.ID, &d.TxDate, &d.Shift, &d.TimeIn, &d.TimeOut, &d.Category, &d.PlateNo, &d.Place,
			&d.WeightInKg, &d.WeightOutKg, &d.NetKg, &d.OperatorIn, &d.VerificationStatus); err != nil {
			return nil, err
		}
		d.TimeIn, d.TimeOut = d.TimeIn.In(timeutil.Location), d.TimeOut.In(timeutil.Location)
		out = append(out, d)
	}
	return out, rows.Err()
}

// withCond returns f's WHERE clause with one more fixed condition.
func withCond(f filter, cond string) string {
	return f.where() + map[bool]string{true: " AND ", false: " WHERE "}[len(f.conds) > 0] + cond
}
