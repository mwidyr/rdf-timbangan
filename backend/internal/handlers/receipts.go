package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/editrules"
	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
	"timbangan/internal/weighing"
)

// ReceiptsHandler serves waste receipts (sheet "Penerimaan" of the client's template).
type ReceiptsHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time // injectable clock; nil means the real time
}

// ReceiptDTO is one receipt as returned by the API, with the master names resolved for display.
type ReceiptDTO struct {
	ID                 int64     `json:"id"`
	TxDate             string    `json:"tx_date"`
	Shift              int       `json:"shift"`
	CategoryID         int64     `json:"category_id"`
	Category           string    `json:"category"`
	VehicleTypeID      *int64    `json:"vehicle_type_id"`
	VehicleType        *string   `json:"vehicle_type"`
	PlateNo            string    `json:"plate_no"`
	DoorNo             string    `json:"door_no"`
	RegionID           *int64    `json:"region_id"`
	Region             *string   `json:"region"`
	OriginID           *int64    `json:"origin_id"`
	Origin             *string   `json:"origin"`
	TimeIn             time.Time `json:"time_in"`
	TimeOut            time.Time `json:"time_out"`
	DurationMin        int       `json:"duration_min"`
	WeightInKg         int       `json:"weight_in_kg"`
	WeightOutKg        int       `json:"weight_out_kg"`
	NetKg              int       `json:"net_kg"`
	Note               string    `json:"note"`
	LocationID         *int64    `json:"location_id"`
	Location           *string   `json:"location"`
	OperatorIn         string    `json:"operator_in"`
	OperatorOut        string    `json:"operator_out"`
	VerificationStatus string    `json:"verification_status"`
	CreatedBy          int64     `json:"created_by"`
	CreatedByName      string    `json:"created_by_name"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

const receiptSelect = `
SELECT r.id, to_char(r.tx_date, 'YYYY-MM-DD'), r.shift,
       r.category_id, rc.name, r.vehicle_type_id, vt.name, r.plate_no, r.door_no,
       r.region_id, rg.name, r.origin_id, o.name,
       r.time_in, r.time_out, r.duration_min, r.weight_in_kg, r.weight_out_kg, r.net_kg,
       r.note, r.location_id, l.name, r.operator_in, r.operator_out, r.verification_status,
       r.created_by, u.full_name, r.created_at, r.updated_at
FROM receipts r
JOIN receipt_categories rc ON rc.id = r.category_id
LEFT JOIN vehicle_types vt ON vt.id = r.vehicle_type_id
LEFT JOIN regions rg ON rg.id = r.region_id
LEFT JOIN origins o ON o.id = r.origin_id
LEFT JOIN locations l ON l.id = r.location_id
JOIN users u ON u.id = r.created_by`

func scanReceipt(row pgx.Row) (ReceiptDTO, error) {
	var d ReceiptDTO
	err := row.Scan(&d.ID, &d.TxDate, &d.Shift,
		&d.CategoryID, &d.Category, &d.VehicleTypeID, &d.VehicleType, &d.PlateNo, &d.DoorNo,
		&d.RegionID, &d.Region, &d.OriginID, &d.Origin,
		&d.TimeIn, &d.TimeOut, &d.DurationMin, &d.WeightInKg, &d.WeightOutKg, &d.NetKg,
		&d.Note, &d.LocationID, &d.Location, &d.OperatorIn, &d.OperatorOut, &d.VerificationStatus,
		&d.CreatedBy, &d.CreatedByName, &d.CreatedAt, &d.UpdatedAt)
	d.TimeIn, d.TimeOut = d.TimeIn.In(timeutil.Location), d.TimeOut.In(timeutil.Location)
	d.CreatedAt, d.UpdatedAt = d.CreatedAt.In(timeutil.Location), d.UpdatedAt.In(timeutil.Location)
	return d, err
}

func getReceipt(ctx context.Context, q querier, id int64, forUpdate bool) (ReceiptDTO, error) {
	query := receiptSelect + " WHERE r.id = $1"
	if forUpdate {
		query += " FOR UPDATE OF r"
	}
	return scanReceipt(q.QueryRow(ctx, query, id))
}

// receiptInput is the create/update body. Derived values (tx_date, shift, duration_min, net_kg) may
// be sent by a client but are ignored: the server always computes them (docs/09 C-06).
type receiptInput struct {
	CategoryID    int64     `json:"category_id"`
	VehicleTypeID *int64    `json:"vehicle_type_id"`
	PlateNo       string    `json:"plate_no"`
	DoorNo        string    `json:"door_no"`
	RegionID      *int64    `json:"region_id"`
	OriginID      *int64    `json:"origin_id"`
	TimeIn        time.Time `json:"time_in"`
	TimeOut       time.Time `json:"time_out"`
	WeightInKg    int       `json:"weight_in_kg"`
	WeightOutKg   int       `json:"weight_out_kg"`
	Note          string    `json:"note"`
	LocationID    *int64    `json:"location_id"`
	OperatorIn    string    `json:"operator_in"`
	OperatorOut   string    `json:"operator_out"`

	// accepted and ignored
	IgnoredTxDate      any `json:"tx_date"`
	IgnoredShift       any `json:"shift"`
	IgnoredDurationMin any `json:"duration_min"`
	IgnoredNetKg       any `json:"net_kg"`
}

type receiptRow struct {
	in      receiptInput
	derived weighing.Derived
	plate   string
	door    string
	note    string
	region  *int64
}

// validate checks the input against the database and the weighing rules. `current` is the stored
// row when updating (so unchanged references to since-deactivated master rows stay valid).
func (h *ReceiptsHandler) validate(ctx context.Context, q querier, in receiptInput, current *ReceiptDTO) (receiptRow, error) {
	out := receiptRow{in: in}

	out.plate = weighing.CleanCode(in.PlateNo)
	if out.plate == "" {
		return out, &weighing.Problem{Field: "plate_no", Message: "plat kendaraan wajib diisi"}
	}
	out.door = weighing.CleanCode(in.DoorNo)
	note, err := weighing.CleanNote(in.Note)
	if err != nil {
		return out, err
	}
	out.note = note

	d, err := weighing.Derive(weighing.Receipt, in.TimeIn, in.TimeOut, in.WeightInKg, in.WeightOutKg, clock(h.Now))
	if err != nil {
		return out, err
	}
	out.derived = d

	var curCat, curVeh, curRegion, curOrigin, curLoc *int64
	if current != nil {
		curCat, curVeh, curRegion, curOrigin, curLoc = &current.CategoryID, current.VehicleTypeID, current.RegionID, current.OriginID, current.LocationID
	}
	if in.CategoryID == 0 {
		return out, &weighing.Problem{Field: "category_id", Message: "kategori wajib diisi"}
	}
	if err := refCheck(ctx, q, "receipt_categories", "category_id", in.CategoryID, curCat); err != nil {
		return out, err
	}
	if err := optRef(ctx, q, "vehicle_types", "vehicle_type_id", in.VehicleTypeID, curVeh); err != nil {
		return out, err
	}
	if err := optRef(ctx, q, "regions", "region_id", in.RegionID, curRegion); err != nil {
		return out, err
	}
	if err := optRef(ctx, q, "origins", "origin_id", in.OriginID, curOrigin); err != nil {
		return out, err
	}
	if err := optRef(ctx, q, "locations", "location_id", in.LocationID, curLoc); err != nil {
		return out, err
	}

	// The origin must belong to the chosen region; when only the origin is given, its region is used.
	out.region = in.RegionID
	if in.OriginID != nil {
		var originRegion *int64
		if err := q.QueryRow(ctx, "SELECT region_id FROM origins WHERE id = $1", *in.OriginID).Scan(&originRegion); err != nil {
			return out, err
		}
		if originRegion != nil {
			if in.RegionID != nil && *in.RegionID != *originRegion {
				return out, &weighing.Problem{Field: "origin_id", Message: "asal bukan bagian dari wilayah yang dipilih"}
			}
			out.region = originRegion
		}
	}
	return out, nil
}

// receiptFilter reads the list filters of the Penerimaan tab; the list and its export share it.
func receiptFilter(r *http.Request) (filter, error) {
	var f filter
	if err := applyCommonFilters(r, &f, "r", "door_no"); err != nil {
		return f, err
	}
	for _, p := range []struct{ param, col string }{
		{"region_id", "r.region_id"}, {"origin_id", "r.origin_id"},
		{"vehicle_type_id", "r.vehicle_type_id"}, {"location_id", "r.location_id"},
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

func (h *ReceiptsHandler) List(w http.ResponseWriter, r *http.Request) {
	f, err := receiptFilter(r)
	if err != nil {
		writeProblem(w, err)
		return
	}
	pg := pageParams(r)

	var sum Summary
	if err := h.Pool.QueryRow(r.Context(), "SELECT count(*), COALESCE(sum(r.net_kg), 0) FROM receipts r"+f.where(), f.args...).Scan(&sum.Count, &sum.NetKg); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load receipts")
		return
	}
	order, err := orderClause(r, map[string]string{"time_in": "r.time_in", "shift": "r.shift", "category": "rc.name"}, "r.time_in", "r.id")
	if err != nil {
		writeProblem(w, err)
		return
	}
	args := append(append([]any{}, f.args...), pg.Size, pg.offset())
	rows, err := h.Pool.Query(r.Context(), receiptSelect+f.where()+
		order+" LIMIT $"+strconv.Itoa(len(f.args)+1)+" OFFSET $"+strconv.Itoa(len(f.args)+2), args...)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load receipts")
		return
	}
	defer rows.Close()
	items := []ReceiptDTO{}
	for rows.Next() {
		d, err := scanReceipt(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load receipts")
			return
		}
		items = append(items, d)
	}
	httpx.JSON(w, http.StatusOK, ListResponse{Items: items, Total: sum.Count, Page: pg.Number, PageSize: pg.Size, Summary: sum})
}

func (h *ReceiptsHandler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	d, err := getReceipt(r.Context(), h.Pool, id, false)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, "data tidak ditemukan")
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "could not load the receipt")
		return
	}
	httpx.JSON(w, http.StatusOK, d)
}

func (h *ReceiptsHandler) Create(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	var in receiptInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	var created ReceiptDTO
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
			`INSERT INTO receipts (tx_date, shift, category_id, vehicle_type_id, plate_no, door_no, region_id, origin_id,
			   time_in, time_out, duration_min, weight_in_kg, weight_out_kg, net_kg, note, location_id,
			   operator_in, operator_out, created_by)
			 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19) RETURNING id`,
			row.derived.Date, row.derived.Shift, in.CategoryID, in.VehicleTypeID, row.plate, row.door, row.region, in.OriginID,
			in.TimeIn, in.TimeOut, row.derived.DurationMin, in.WeightInKg, in.WeightOutKg, row.derived.NetKg, row.note, in.LocationID,
			in.OperatorIn, in.OperatorOut, actor.ID).Scan(&id)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if created, err = getReceipt(r.Context(), tx, id, false); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "receipts", EntityID: strconv.FormatInt(id, 10), New: toMap(created)}, nil
	})
	if err != nil {
		h.fail(w, err, "could not save the receipt")
		return
	}
	httpx.JSON(w, http.StatusCreated, created)
}

func (h *ReceiptsHandler) Update(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	var in receiptInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	var updated ReceiptDTO
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		before, err := getReceipt(r.Context(), tx, id, true)
		if err != nil {
			return store.AuditEntry{}, err
		}
		oldDate, _ := time.ParseInLocation("2006-01-02", before.TxDate, timeutil.Location)
		grant, err := checkEdit(r.Context(), tx, actor, "receipt", id, "edit", oldDate, clock(h.Now))
		if err != nil {
			return store.AuditEntry{}, err
		}
		row, err := h.validate(r.Context(), tx, in, &before)
		if err != nil {
			return store.AuditEntry{}, err
		}
		// Moving a transaction to another date must also be allowed on the new date.
		if !row.derived.Date.Equal(oldDate) && grant == 0 {
			if d := editrules.Check(actor.Role, row.derived.Date, clock(h.Now)); d != editrules.Allowed {
				return store.AuditEntry{}, &denied{d}
			}
		}
		_, err = tx.Exec(r.Context(),
			`UPDATE receipts SET tx_date=$1, shift=$2, category_id=$3, vehicle_type_id=$4, plate_no=$5, door_no=$6,
			   region_id=$7, origin_id=$8, time_in=$9, time_out=$10, duration_min=$11, weight_in_kg=$12,
			   weight_out_kg=$13, net_kg=$14, note=$15, location_id=$16, operator_in=$17, operator_out=$18, updated_at=now()
			 WHERE id=$19`,
			row.derived.Date, row.derived.Shift, in.CategoryID, in.VehicleTypeID, row.plate, row.door, row.region, in.OriginID,
			in.TimeIn, in.TimeOut, row.derived.DurationMin, in.WeightInKg, in.WeightOutKg, row.derived.NetKg, row.note, in.LocationID,
			in.OperatorIn, in.OperatorOut, id)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if updated, err = getReceipt(r.Context(), tx, id, false); err != nil {
			return store.AuditEntry{}, err
		}
		oldVals, newVals := diff(toMap(before), toMap(updated))
		reset, err := resetVerification(r.Context(), tx, "receipts", id, updated.VerificationStatus, oldVals, newVals)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if reset {
			updated.VerificationStatus = "belum_diverifikasi"
		}
		entry := store.AuditEntry{UserID: &actor.ID, Action: "update", Entity: "receipts", EntityID: strconv.FormatInt(id, 10), Old: oldVals, New: newVals}
		if grant != 0 {
			if entry.Reason, err = consumeGrant(r.Context(), tx, grant, actor, clock(h.Now)); err != nil {
				return store.AuditEntry{}, err
			}
		}
		return entry, nil
	})
	if err != nil {
		h.fail(w, err, "could not update the receipt")
		return
	}
	httpx.JSON(w, http.StatusOK, updated)
}

func (h *ReceiptsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		before, err := getReceipt(r.Context(), tx, id, true)
		if err != nil {
			return store.AuditEntry{}, err
		}
		txDate, _ := time.ParseInLocation("2006-01-02", before.TxDate, timeutil.Location)
		grant, err := checkEdit(r.Context(), tx, actor, "receipt", id, "delete", txDate, clock(h.Now))
		if err != nil {
			return store.AuditEntry{}, err
		}
		if _, err := tx.Exec(r.Context(), "DELETE FROM receipts WHERE id = $1", id); err != nil {
			return store.AuditEntry{}, err
		}
		entry := store.AuditEntry{UserID: &actor.ID, Action: "delete", Entity: "receipts", EntityID: strconv.FormatInt(id, 10), Old: toMap(before)}
		if grant != 0 {
			if entry.Reason, err = consumeGrant(r.Context(), tx, grant, actor, clock(h.Now)); err != nil {
				return store.AuditEntry{}, err
			}
		}
		return entry, nil
	})
	if err != nil {
		h.fail(w, err, "could not delete the receipt")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

type verificationInput struct {
	Status string `json:"status"`
}

func (h *ReceiptsHandler) SetVerification(w http.ResponseWriter, r *http.Request) {
	setVerification(w, r, h.Pool, "receipts")
}

// fail maps an error from the transactional work to the right HTTP answer.
func (h *ReceiptsHandler) fail(w http.ResponseWriter, err error, fallback string) {
	failTx(w, err, fallback)
}

// denied carries an edit-rule decision out of a transaction callback so nothing is committed.
type denied struct{ d editrules.Decision }

func (e *denied) Error() string { return "not allowed" }

func failTx(w http.ResponseWriter, err error, fallback string) {
	var dn *denied
	var ce *clientError
	switch {
	case errors.As(err, &ce):
		httpx.Error(w, ce.status, ce.msg)
	case errors.As(err, &dn):
		decideEdit(w, dn.d, "mengubah data ini")
	case writeProblem(w, err):
	case errors.Is(err, pgx.ErrNoRows):
		httpx.Error(w, http.StatusNotFound, "data tidak ditemukan")
	default:
		httpx.Error(w, http.StatusInternalServerError, fallback)
	}
}

// setVerification changes only the verification status of a receipt or output (Plant Manager and
// Kepala Pelaksana; the route enforces the roles). It is audited like any other update.
func setVerification(w http.ResponseWriter, r *http.Request, pool *pgxpool.Pool, table string) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	var in verificationInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	if !validVerification(in.Status) {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "status", "status verifikasi tidak dikenal")
		return
	}
	err := store.WithAudit(r.Context(), pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var old string
		if err := tx.QueryRow(r.Context(), "SELECT verification_status FROM "+table+" WHERE id = $1 FOR UPDATE", id).Scan(&old); err != nil {
			return store.AuditEntry{}, err
		}
		if _, err := tx.Exec(r.Context(), "UPDATE "+table+" SET verification_status = $1, updated_at = now() WHERE id = $2", in.Status, id); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "update", Entity: table, EntityID: strconv.FormatInt(id, 10),
			Old: map[string]any{"verification_status": old}, New: map[string]any{"verification_status": in.Status}}, nil
	})
	if err != nil {
		failTx(w, err, "could not change the verification status")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": in.Status})
}
