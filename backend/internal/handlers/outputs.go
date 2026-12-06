package handlers

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/editrules"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
	"timbangan/internal/weighing"
)

// OutputsHandler serves production results and deliveries (sheet "Hasil Produksi & Pengiriman").
// A row is a delivery when its location is an offtaker; everything else is production.
type OutputsHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

type OutputDTO struct {
	ID                 int64     `json:"id"`
	Kind               string    `json:"kind"` // production | delivery
	TxDate             string    `json:"tx_date"`
	Shift              int       `json:"shift"`
	CategoryID         int64     `json:"category_id"`
	Category           string    `json:"category"`
	Flow               string    `json:"flow"`
	PlateNo            string    `json:"plate_no"`
	DriverID           *int64    `json:"driver_id"`
	Driver             *string   `json:"driver"`
	LocationID         int64     `json:"location_id"`
	Location           string    `json:"location"`
	LineID             *int64    `json:"line_id"`
	Line               *string   `json:"line"`
	TimeIn             time.Time `json:"time_in"`
	TimeOut            time.Time `json:"time_out"`
	DurationMin        int       `json:"duration_min"`
	WeightInKg         int       `json:"weight_in_kg"`
	WeightOutKg        int       `json:"weight_out_kg"`
	NetKg              int       `json:"net_kg"`
	ReceiptNo          string    `json:"receipt_no"`
	ShipperName        string    `json:"shipper_name"`
	Note               string    `json:"note"`
	OperatorIn         string    `json:"operator_in"`
	OperatorOut        string    `json:"operator_out"`
	VerificationStatus string    `json:"verification_status"`
	CreatedBy          int64     `json:"created_by"`
	CreatedByName      string    `json:"created_by_name"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

const outputSelect = `
SELECT x.id, CASE WHEN l.is_offtaker THEN 'delivery' ELSE 'production' END,
       to_char(x.tx_date, 'YYYY-MM-DD'), x.shift,
       x.category_id, oc.name, oc.flow, x.plate_no, x.driver_id, d.name,
       x.location_id, l.name, x.line_id, pl.name,
       x.time_in, x.time_out, x.duration_min, x.weight_in_kg, x.weight_out_kg, x.net_kg,
       x.receipt_no, x.shipper_name, x.note, x.operator_in, x.operator_out, x.verification_status,
       x.created_by, u.full_name, x.created_at, x.updated_at
FROM outputs x
JOIN output_categories oc ON oc.id = x.category_id
JOIN locations l ON l.id = x.location_id
LEFT JOIN drivers d ON d.id = x.driver_id
LEFT JOIN production_lines pl ON pl.id = x.line_id
JOIN users u ON u.id = x.created_by`

func scanOutput(row pgx.Row) (OutputDTO, error) {
	var d OutputDTO
	err := row.Scan(&d.ID, &d.Kind, &d.TxDate, &d.Shift,
		&d.CategoryID, &d.Category, &d.Flow, &d.PlateNo, &d.DriverID, &d.Driver,
		&d.LocationID, &d.Location, &d.LineID, &d.Line,
		&d.TimeIn, &d.TimeOut, &d.DurationMin, &d.WeightInKg, &d.WeightOutKg, &d.NetKg,
		&d.ReceiptNo, &d.ShipperName, &d.Note, &d.OperatorIn, &d.OperatorOut, &d.VerificationStatus,
		&d.CreatedBy, &d.CreatedByName, &d.CreatedAt, &d.UpdatedAt)
	d.TimeIn, d.TimeOut = d.TimeIn.In(timeutil.Location), d.TimeOut.In(timeutil.Location)
	d.CreatedAt, d.UpdatedAt = d.CreatedAt.In(timeutil.Location), d.UpdatedAt.In(timeutil.Location)
	return d, err
}

func getOutput(ctx context.Context, q querier, id int64, forUpdate bool) (OutputDTO, error) {
	query := outputSelect + " WHERE x.id = $1"
	if forUpdate {
		query += " FOR UPDATE OF x"
	}
	return scanOutput(q.QueryRow(ctx, query, id))
}

type outputInput struct {
	CategoryID  int64     `json:"category_id"`
	PlateNo     string    `json:"plate_no"`
	DriverID    *int64    `json:"driver_id"`
	LocationID  int64     `json:"location_id"`
	LineID      *int64    `json:"line_id"`
	TimeIn      time.Time `json:"time_in"`
	TimeOut     time.Time `json:"time_out"`
	WeightInKg  int       `json:"weight_in_kg"`
	WeightOutKg int       `json:"weight_out_kg"`
	ReceiptNo   string    `json:"receipt_no"`
	ShipperName string    `json:"shipper_name"`
	Note        string    `json:"note"`
	OperatorIn  string    `json:"operator_in"`
	OperatorOut string    `json:"operator_out"`

	IgnoredTxDate      any `json:"tx_date"`
	IgnoredShift       any `json:"shift"`
	IgnoredDurationMin any `json:"duration_min"`
	IgnoredNetKg       any `json:"net_kg"`
	IgnoredKind        any `json:"kind"`
}

type outputRow struct {
	derived     weighing.Derived
	plate       string
	note        string
	receiptNo   string
	shipperName string
}

const (
	maxReceiptNoLength   = 50
	maxShipperNameLength = 100
)

func (h *OutputsHandler) validate(ctx context.Context, q querier, in outputInput, current *OutputDTO) (outputRow, error) {
	var out outputRow
	out.plate = weighing.CleanCode(in.PlateNo)
	if out.plate == "" {
		return out, &weighing.Problem{Field: "plate_no", Message: "plat kendaraan wajib diisi"}
	}
	note, err := weighing.CleanNote(in.Note)
	if err != nil {
		return out, err
	}
	out.note = note
	out.receiptNo = strings.TrimSpace(in.ReceiptNo)
	if utf8.RuneCountInString(out.receiptNo) > maxReceiptNoLength {
		return out, &weighing.Problem{Field: "receipt_no", Message: "no. struk maksimal 50 karakter"}
	}
	out.shipperName = strings.Join(strings.Fields(in.ShipperName), " ")
	if utf8.RuneCountInString(out.shipperName) > maxShipperNameLength {
		return out, &weighing.Problem{Field: "shipper_name", Message: "nama ekspenditur maksimal 100 karakter"}
	}

	d, err := weighing.Derive(weighing.Output, in.TimeIn, in.TimeOut, in.WeightInKg, in.WeightOutKg, clock(h.Now))
	if err != nil {
		return out, err
	}
	out.derived = d

	var curCat, curLoc, curDriver, curLine *int64
	if current != nil {
		curCat, curLoc, curDriver, curLine = &current.CategoryID, &current.LocationID, current.DriverID, current.LineID
	}
	if in.CategoryID == 0 {
		return out, &weighing.Problem{Field: "category_id", Message: "kategori wajib diisi"}
	}
	if in.LocationID == 0 {
		return out, &weighing.Problem{Field: "location_id", Message: "lokasi tujuan wajib diisi"}
	}
	if err := refCheck(ctx, q, "output_categories", "category_id", in.CategoryID, curCat); err != nil {
		return out, err
	}
	if err := refCheck(ctx, q, "locations", "location_id", in.LocationID, curLoc); err != nil {
		return out, err
	}
	if err := optRef(ctx, q, "drivers", "driver_id", in.DriverID, curDriver); err != nil {
		return out, err
	}
	return out, optRef(ctx, q, "production_lines", "line_id", in.LineID, curLine)
}

// outputFilter reads the list filters of the Produksi and Pengiriman tabs; the list and its export share it.
func outputFilter(r *http.Request) (filter, error) {
	var f filter
	if err := applyCommonFilters(r, &f, "x", "receipt_no"); err != nil {
		return f, err
	}
	switch kind := r.URL.Query().Get("kind"); kind {
	case "":
	case "production":
		f.conds = append(f.conds, "NOT l.is_offtaker")
	case "delivery":
		f.conds = append(f.conds, "l.is_offtaker")
	default:
		return f, &weighing.Problem{Field: "kind", Message: "kind harus production atau delivery"}
	}
	for _, p := range []struct{ param, col string }{
		{"location_id", "x.location_id"}, {"line_id", "x.line_id"}, {"driver_id", "x.driver_id"},
	} {
		v, ok, err := intParam(r, p.param)
		if err != nil {
			return f, err
		}
		if ok {
			f.add(p.col+" = ?", v)
		}
	}
	return f, nil
}

// List serves both tabs: kind=production (default tab "Produksi") or kind=delivery (tab "Pengiriman").
func (h *OutputsHandler) List(w http.ResponseWriter, r *http.Request) {
	f, err := outputFilter(r)
	if err != nil {
		writeProblem(w, err)
		return
	}
	pg := pageParams(r)
	from := " FROM outputs x JOIN locations l ON l.id = x.location_id"

	var sum Summary
	if err := h.Pool.QueryRow(r.Context(), "SELECT count(*), COALESCE(sum(x.net_kg), 0)"+from+f.where(), f.args...).Scan(&sum.Count, &sum.NetKg); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load outputs")
		return
	}
	order, err := orderClause(r, map[string]string{"time_in": "x.time_in", "shift": "x.shift", "category": "oc.name"}, "x.time_in", "x.id")
	if err != nil {
		writeProblem(w, err)
		return
	}
	args := append(append([]any{}, f.args...), pg.Size, pg.offset())
	rows, err := h.Pool.Query(r.Context(), outputSelect+f.where()+
		order+" LIMIT $"+strconv.Itoa(len(f.args)+1)+" OFFSET $"+strconv.Itoa(len(f.args)+2), args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load outputs")
		return
	}
	defer rows.Close()
	items := []OutputDTO{}
	for rows.Next() {
		d, err := scanOutput(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load outputs")
			return
		}
		items = append(items, d)
	}
	httpx.JSON(w, http.StatusOK, ListResponse{Items: items, Total: sum.Count, Page: pg.Number, PageSize: pg.Size, Summary: sum})
}

func (h *OutputsHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	d, err := getOutput(r.Context(), h.Pool, id, false)
	if err != nil {
		failTx(w, err, "could not load the entry")
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *OutputsHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	var in outputInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	var created OutputDTO
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		row, err := h.validate(r.Context(), tx, in, nil)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if d := editrules.CanCreate(actor.Role, row.derived.Date, clock(h.Now)); d != editrules.Allowed {
			return store.AuditEntry{}, &denied{d}
		}
		var id int64
		err = tx.QueryRow(r.Context(),
			`INSERT INTO outputs (tx_date, shift, category_id, plate_no, driver_id, location_id, line_id,
			   time_in, time_out, duration_min, weight_in_kg, weight_out_kg, net_kg, receipt_no, shipper_name,
			   note, operator_in, operator_out, created_by)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19) RETURNING id`,
			row.derived.Date, row.derived.Shift, in.CategoryID, row.plate, in.DriverID, in.LocationID, in.LineID,
			in.TimeIn, in.TimeOut, row.derived.DurationMin, in.WeightInKg, in.WeightOutKg, row.derived.NetKg, row.receiptNo, row.shipperName,
			row.note, in.OperatorIn, in.OperatorOut, actor.ID).Scan(&id)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if created, err = getOutput(r.Context(), tx, id, false); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "outputs", EntityID: strconv.FormatInt(id, 10), New: toMap(created)}, nil
	})
	if err != nil {
		failTx(w, err, "could not save the entry")
		return
	}
	httpx.JSON(w, http.StatusCreated, created)
}

func (h *OutputsHandler) Update(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	var in outputInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	var updated OutputDTO
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		before, err := getOutput(r.Context(), tx, id, true)
		if err != nil {
			return store.AuditEntry{}, err
		}
		oldDate, _ := time.ParseInLocation("2006-01-02", before.TxDate, timeutil.Location)
		grant, err := checkEdit(r.Context(), tx, actor, "output", id, "edit", oldDate, clock(h.Now))
		if err != nil {
			return store.AuditEntry{}, err
		}
		row, err := h.validate(r.Context(), tx, in, &before)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if !row.derived.Date.Equal(oldDate) && grant == 0 {
			if d := editrules.Check(actor.Role, row.derived.Date, clock(h.Now)); d != editrules.Allowed {
				return store.AuditEntry{}, &denied{d}
			}
		}
		_, err = tx.Exec(r.Context(),
			`UPDATE outputs SET tx_date=$1, shift=$2, category_id=$3, plate_no=$4, driver_id=$5, location_id=$6, line_id=$7,
			   time_in=$8, time_out=$9, duration_min=$10, weight_in_kg=$11, weight_out_kg=$12, net_kg=$13,
			   receipt_no=$14, shipper_name=$15, note=$16, operator_in=$17, operator_out=$18, updated_at=now()
			 WHERE id=$19`,
			row.derived.Date, row.derived.Shift, in.CategoryID, row.plate, in.DriverID, in.LocationID, in.LineID,
			in.TimeIn, in.TimeOut, row.derived.DurationMin, in.WeightInKg, in.WeightOutKg, row.derived.NetKg,
			row.receiptNo, row.shipperName, row.note, in.OperatorIn, in.OperatorOut, id)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if updated, err = getOutput(r.Context(), tx, id, false); err != nil {
			return store.AuditEntry{}, err
		}
		oldVals, newVals := diff(toMap(before), toMap(updated))
		reset, err := resetVerification(r.Context(), tx, "outputs", id, updated.VerificationStatus, oldVals, newVals)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if reset {
			updated.VerificationStatus = "belum_diverifikasi"
		}
		entry := store.AuditEntry{UserID: &actor.ID, Action: "update", Entity: "outputs", EntityID: strconv.FormatInt(id, 10), Old: oldVals, New: newVals}
		if grant != 0 {
			if entry.Reason, err = consumeGrant(r.Context(), tx, grant, actor, clock(h.Now)); err != nil {
				return store.AuditEntry{}, err
			}
		}
		return entry, nil
	})
	if err != nil {
		failTx(w, err, "could not update the entry")
		return
	}
	httpx.JSON(w, http.StatusOK, updated)
}

func (h *OutputsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		before, err := getOutput(r.Context(), tx, id, true)
		if err != nil {
			return store.AuditEntry{}, err
		}
		txDate, _ := time.ParseInLocation("2006-01-02", before.TxDate, timeutil.Location)
		grant, err := checkEdit(r.Context(), tx, actor, "output", id, "delete", txDate, clock(h.Now))
		if err != nil {
			return store.AuditEntry{}, err
		}
		if _, err := tx.Exec(r.Context(), "DELETE FROM outputs WHERE id = $1", id); err != nil {
			return store.AuditEntry{}, err
		}
		entry := store.AuditEntry{UserID: &actor.ID, Action: "delete", Entity: "outputs", EntityID: strconv.FormatInt(id, 10), Old: toMap(before)}
		if grant != 0 {
			if entry.Reason, err = consumeGrant(r.Context(), tx, grant, actor, clock(h.Now)); err != nil {
				return store.AuditEntry{}, err
			}
		}
		return entry, nil
	})
	if err != nil {
		failTx(w, err, "could not delete the entry")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

func (h *OutputsHandler) SetVerification(w http.ResponseWriter, r *http.Request) {
	setVerification(w, r, h.Pool, "outputs")
}
