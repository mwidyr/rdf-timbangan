package handlers

import (
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/timeutil"
)

// RegionsHandler serves the "Penerimaan Wilayah" tab: waste received from the regions, per region and
// kecamatan, for Fresh Waste and TPS 3R separately. The client's Beranda shows today only; the date
// range exists so the same numbers can be checked for another day (and later in Laporan).
type RegionsHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type OriginFigure struct {
	Origin string `json:"origin"`
	Agg
}

type RegionFigure struct {
	Region  string         `json:"region"`
	Origins []OriginFigure `json:"origins"`
	Agg
}

type RegionCategory struct {
	Category string         `json:"category"`
	Total    Agg            `json:"total"`
	Regions  []RegionFigure `json:"regions"`
}

type RegionsResponse struct {
	DateFrom   string           `json:"date_from"`
	DateTo     string           `json:"date_to"`
	Categories []RegionCategory `json:"categories"`
}

// receivedCategories are the two receipt categories the tab covers, always returned in this order
// (even when empty) so the page layout does not jump when a category has no trip yet.
var receivedCategories = []string{"Fresh Waste", "TPS 3R"}

func (h *RegionsHandler) Get(w http.ResponseWriter, r *http.Request) {
	today := timeutil.DateOf(clock(h.Now)).Format("2006-01-02")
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

	rows, err := h.Pool.Query(r.Context(), `SELECT rc.name, COALESCE(g.name, '(tanpa wilayah)'), COALESCE(o.name, '(tanpa asal)'),
			count(*), COALESCE(sum(t.net_kg), 0)
		FROM receipts t JOIN receipt_categories rc ON rc.id = t.category_id
		LEFT JOIN regions g ON g.id = t.region_id LEFT JOIN origins o ON o.id = t.origin_id
		WHERE t.tx_date BETWEEN $1::date AND $2::date AND lower(rc.name) IN ('fresh waste', 'tps 3r')
		GROUP BY 1, 2, 3 ORDER BY 2, 3`, from, to)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the regions")
		return
	}
	defer rows.Close()

	resp := RegionsResponse{DateFrom: from, DateTo: to}
	byName := map[string]*RegionCategory{}
	for _, name := range receivedCategories {
		resp.Categories = append(resp.Categories, RegionCategory{Category: name, Regions: []RegionFigure{}})
	}
	for i := range resp.Categories {
		byName[resp.Categories[i].Category] = &resp.Categories[i]
	}
	for rows.Next() {
		var cat, region, origin string
		var trips, kg int64
		if err := rows.Scan(&cat, &region, &origin, &trips, &kg); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the regions")
			return
		}
		c := byName[canonicalCategory(cat)]
		if c == nil {
			continue
		}
		c.Total.add(kg, trips)
		if n := len(c.Regions); n == 0 || c.Regions[n-1].Region != region {
			c.Regions = append(c.Regions, RegionFigure{Region: region, Origins: []OriginFigure{}})
		}
		g := &c.Regions[len(c.Regions)-1]
		g.add(kg, trips)
		g.Origins = append(g.Origins, OriginFigure{Origin: origin, Agg: Agg{NetKg: kg, Trips: trips}})
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the regions")
		return
	}
	httpx.JSON(w, http.StatusOK, resp)
}

// canonicalCategory maps the stored name (any letter case) onto receivedCategories.
func canonicalCategory(name string) string {
	for _, c := range receivedCategories {
		if len(c) == len(name) && strings.EqualFold(c, name) {
			return c
		}
	}
	return ""
}
