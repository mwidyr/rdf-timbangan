package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/timeutil"
)

// WeighingsHandler serves the combined read-only "Timbangan" view: receipts, production results and
// deliveries in one list, newest first.
type WeighingsHandler struct {
	Pool *pgxpool.Pool
}

// WeighingDTO is the common shape of a transaction in the combined list.
type WeighingDTO struct {
	Kind               string    `json:"kind"` // receipt | production | delivery
	ID                 int64     `json:"id"`
	TxDate             string    `json:"tx_date"`
	Shift              int       `json:"shift"`
	TimeIn             time.Time `json:"time_in"`
	TimeOut            time.Time `json:"time_out"`
	Category           string    `json:"category"`
	PlateNo            string    `json:"plate_no"`
	Place              string    `json:"place"` // origin (receipts) or destination (outputs)
	WeightInKg         int       `json:"weight_in_kg"`
	WeightOutKg        int       `json:"weight_out_kg"`
	NetKg              int       `json:"net_kg"`
	OperatorIn         string    `json:"operator_in"`
	VerificationStatus string    `json:"verification_status"`
}

// The two halves share column names so one outer query can filter and page the union.
const weighingUnion = `
SELECT 'receipt' AS kind, r.id, r.tx_date, r.shift, r.time_in, r.time_out, rc.name AS category, r.plate_no,
       COALESCE(o.name, '') AS place, r.weight_in_kg, r.weight_out_kg, r.net_kg, r.operator_in, r.verification_status,
       r.category_id
FROM receipts r
JOIN receipt_categories rc ON rc.id = r.category_id
LEFT JOIN origins o ON o.id = r.origin_id
UNION ALL
SELECT CASE WHEN l.is_offtaker THEN 'delivery' ELSE 'production' END, x.id, x.tx_date, x.shift, x.time_in, x.time_out, oc.name, x.plate_no,
       l.name, x.weight_in_kg, x.weight_out_kg, x.net_kg, x.operator_in, x.verification_status,
       x.category_id
FROM outputs x
JOIN output_categories oc ON oc.id = x.category_id
JOIN locations l ON l.id = x.location_id`

func (h *WeighingsHandler) List(w http.ResponseWriter, r *http.Request) {
	var f filter
	// category_id is ambiguous across the two category tables, so it is not offered here.
	if v, ok, err := dateParam(r, "date_from"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		f.add("t.tx_date >= ?::date", v)
	}
	if v, ok, err := dateParam(r, "date_to"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		f.add("t.tx_date <= ?::date", v)
	}
	if v, ok, err := intParam(r, "shift"); err != nil {
		writeProblem(w, err)
		return
	} else if ok {
		f.add("t.shift = ?", v)
	}
	if s := r.URL.Query().Get("status"); s != "" {
		if !validVerification(s) {
			httpx.FieldError(w, http.StatusUnprocessableEntity, "status", "status verifikasi tidak dikenal")
			return
		}
		f.add("t.verification_status = ?", s)
	}
	switch kind := r.URL.Query().Get("kind"); kind {
	case "":
	case "receipt", "production", "delivery":
		f.add("t.kind = ?", kind)
	default:
		httpx.FieldError(w, http.StatusUnprocessableEntity, "kind", "kind harus receipt, production, atau delivery")
		return
	}
	if q := r.URL.Query().Get("q"); q != "" {
		f.add("t.plate_no ILIKE ? ESCAPE '\\'", "%"+escapeLike(q)+"%")
	}
	pg := pageParams(r)

	var sum Summary
	if err := h.Pool.QueryRow(r.Context(), "SELECT count(*), COALESCE(sum(t.net_kg), 0) FROM ("+weighingUnion+") t"+f.where(), f.args...).Scan(&sum.Count, &sum.NetKg); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load weighings")
		return
	}
	order, err := orderClause(r, map[string]string{"time_in": "t.time_in", "shift": "t.shift", "category": "t.category"}, "t.time_in", "t.id")
	if err != nil {
		writeProblem(w, err)
		return
	}
	args := append(append([]any{}, f.args...), pg.Size, pg.offset())
	rows, err := h.Pool.Query(r.Context(),
		`SELECT t.kind, t.id, to_char(t.tx_date, 'YYYY-MM-DD'), t.shift, t.time_in, t.time_out, t.category, t.plate_no, t.place,
		        t.weight_in_kg, t.weight_out_kg, t.net_kg, t.operator_in, t.verification_status
		 FROM (`+weighingUnion+`) t`+f.where()+
			order+" LIMIT $"+strconv.Itoa(len(f.args)+1)+" OFFSET $"+strconv.Itoa(len(f.args)+2), args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load weighings")
		return
	}
	defer rows.Close()
	items := []WeighingDTO{}
	for rows.Next() {
		var d WeighingDTO
		if err := rows.Scan(&d.Kind, &d.ID, &d.TxDate, &d.Shift, &d.TimeIn, &d.TimeOut, &d.Category, &d.PlateNo, &d.Place,
			&d.WeightInKg, &d.WeightOutKg, &d.NetKg, &d.OperatorIn, &d.VerificationStatus); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load weighings")
			return
		}
		d.TimeIn, d.TimeOut = d.TimeIn.In(timeutil.Location), d.TimeOut.In(timeutil.Location)
		items = append(items, d)
	}
	httpx.JSON(w, http.StatusOK, ListResponse{Items: items, Total: sum.Count, Page: pg.Number, PageSize: pg.Size, Summary: sum})
}
