package handlers

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/importer"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
	"timbangan/internal/timeutil"
)

// ImportsHandler runs the Excel import (docs/06-excel-import.md): upload creates a preview batch,
// the admin maps unknown values, and confirming writes the valid rows in one transaction.
// Routes are Plant Manager and Kepala Pelaksana only.
type ImportsHandler struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

const (
	maxUploadBytes   = 20 << 20 // 20 MB
	previewTTL       = 24 * time.Hour
	maxProblemsShown = 200
	sampleRows       = 10
	insertChunk      = 500
)

type batchDTO struct {
	ID            int64      `json:"id"`
	Kind          string     `json:"kind"`
	Filename      string     `json:"filename"`
	Status        string     `json:"status"`
	TotalRows     int        `json:"total_rows"`
	ImportedRows  int        `json:"imported_rows"`
	SkippedRows   int        `json:"skipped_rows"`
	CreatedByName string     `json:"created_by_name"`
	CreatedAt     time.Time  `json:"created_at"`
	ConfirmedAt   *time.Time `json:"confirmed_at"`
}

type summary struct {
	Total     int `json:"total"`
	OK        int `json:"ok"`
	Problem   int `json:"problem"`
	Duplicate int `json:"duplicate"`
	Warnings  int `json:"warnings"`  // rows that will be imported but carry a warning
	Blacklist int `json:"blacklist"` // problem rows whose origin is BLACKLIST: never imported
}

type problemRow struct {
	RowNo    int                `json:"row_no"`
	Status   string             `json:"status"`
	Problems []importer.Problem `json:"problems"`
}

type sampleRow struct {
	RowNo    int    `json:"row_no"`
	Date     string `json:"date"`
	TimeIn   string `json:"time_in"`
	Plate    string `json:"plate_no"`
	Category string `json:"category"`
	Place    string `json:"place"`
	NetKg    int    `json:"net_kg"`
}

type evalResponse struct {
	Batch             batchDTO           `json:"batch"`
	Summary           summary            `json:"summary"`
	Unknown           []importer.Unknown `json:"unknown"`
	Problems          []problemRow       `json:"problems"`
	ProblemsTruncated bool               `json:"problems_truncated"`
	Sample            []sampleRow        `json:"sample"`
	// AlreadyImportedBatch is set when a file with the same content was imported before.
	AlreadyImportedBatch *int64 `json:"already_imported_batch,omitempty"`
	// PreviousImports lists confirmed imports of the same kind that have the same file name or the
	// same content, so the admin sees how many rows that file already brought in.
	PreviousImports []previousImport `json:"previous_imports,omitempty"`
}

type previousImport struct {
	ID           int64     `json:"id"`
	Filename     string    `json:"filename"`
	ImportedRows int       `json:"imported_rows"`
	SkippedRows  int       `json:"skipped_rows"`
	ConfirmedAt  time.Time `json:"confirmed_at"`
	SameContent  bool      `json:"same_content"`
}

func (h *ImportsHandler) now() time.Time { return clock(h.Now) }

// ---- loading ----------------------------------------------------------------------------------

func loadRefs(ctx context.Context, q querier, table string) ([]importer.Ref, error) {
	rows, err := q.Query(ctx, "SELECT id, name, is_active FROM "+table+" ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []importer.Ref
	for rows.Next() {
		var r importer.Ref
		if err := rows.Scan(&r.ID, &r.Name, &r.Active); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func loadMasters(ctx context.Context, q querier, kind importer.Kind) (importer.Masters, error) {
	var m importer.Masters
	var err error
	catTable := "receipt_categories"
	if kind == importer.Outputs {
		catTable = "output_categories"
	}
	if m.Categories, err = loadRefs(ctx, q, catTable); err != nil {
		return m, err
	}
	if m.VehicleTypes, err = loadRefs(ctx, q, "vehicle_types"); err != nil {
		return m, err
	}
	if m.Regions, err = loadRefs(ctx, q, "regions"); err != nil {
		return m, err
	}
	if m.Locations, err = loadRefs(ctx, q, "locations"); err != nil {
		return m, err
	}
	if m.Drivers, err = loadRefs(ctx, q, "drivers"); err != nil {
		return m, err
	}
	if m.Lines, err = loadRefs(ctx, q, "production_lines"); err != nil {
		return m, err
	}
	rows, err := q.Query(ctx, "SELECT id, name, is_active, region_id, kind FROM origins ORDER BY id")
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var o importer.OriginRef
		if err := rows.Scan(&o.ID, &o.Name, &o.Active, &o.RegionID, &o.Kind); err != nil {
			return m, err
		}
		m.Origins = append(m.Origins, o)
	}
	return m, rows.Err()
}

// existingKeys loads the duplicate keys of stored transactions inside the file's date range.
func existingKeys(ctx context.Context, q querier, kind importer.Kind, rows []importer.RawRow) (map[string]bool, error) {
	out := map[string]bool{}
	from, to, ok := importer.DateRange(rows)
	if !ok {
		return out, nil
	}
	table := "receipts"
	if kind == importer.Outputs {
		table = "outputs"
	}
	// One day of slack on both sides: a row's date is its entry date, but be generous at the edges.
	r, err := q.Query(ctx, "SELECT time_in, plate_no, weight_in_kg, weight_out_kg FROM "+table+" WHERE tx_date BETWEEN $1 AND $2",
		from.AddDate(0, 0, -1), to.AddDate(0, 0, 1))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	for r.Next() {
		var ti time.Time
		var plate string
		var wi, wo int
		if err := r.Scan(&ti, &plate, &wi, &wo); err != nil {
			return nil, err
		}
		out[importer.DupKey(ti, plate, wi, wo)] = true
	}
	return out, r.Err()
}

func loadRawRows(ctx context.Context, q querier, batchID int64) ([]importer.RawRow, error) {
	r, err := q.Query(ctx, "SELECT row_no, raw FROM import_rows WHERE batch_id = $1 ORDER BY row_no", batchID)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	var out []importer.RawRow
	for r.Next() {
		var row importer.RawRow
		var raw []byte
		if err := r.Scan(&row.RowNo, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &row.Cells); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, r.Err()
}

func getBatch(ctx context.Context, q querier, id int64, forUpdate bool) (batchDTO, string, error) {
	var b batchDTO
	var hash string
	query := `SELECT b.id, b.kind, b.filename, b.status, b.total_rows, b.imported_rows, b.skipped_rows, u.full_name, b.created_at, b.confirmed_at, b.file_hash
	          FROM import_batches b JOIN users u ON u.id = b.created_by WHERE b.id = $1`
	if forUpdate {
		query += " FOR UPDATE OF b"
	}
	err := q.QueryRow(ctx, query, id).Scan(&b.ID, &b.Kind, &b.Filename, &b.Status, &b.TotalRows, &b.ImportedRows, &b.SkippedRows, &b.CreatedByName, &b.CreatedAt, &b.ConfirmedAt, &hash)
	b.CreatedAt = b.CreatedAt.In(timeutil.Location)
	return b, hash, err
}

// ---- evaluation -------------------------------------------------------------------------------

type evaluation struct {
	rows    []importer.RawRow
	results []importer.RowResult
	unknown []importer.Unknown
	masters importer.Masters
}

func (h *ImportsHandler) evaluate(ctx context.Context, q querier, kind importer.Kind, rows []importer.RawRow, mapping importer.Mapping) (evaluation, error) {
	masters, err := loadMasters(ctx, q, kind)
	if err != nil {
		return evaluation{}, err
	}
	existing, err := existingKeys(ctx, q, kind, rows)
	if err != nil {
		return evaluation{}, err
	}
	res, unknown := importer.Evaluate(kind, rows, masters, mapping, importer.Options{Now: h.now(), Existing: existing})
	return evaluation{rows: rows, results: res, unknown: unknown, masters: masters}, nil
}

func (ev evaluation) summary() summary {
	s := summary{Total: len(ev.results)}
	for _, r := range ev.results {
		switch r.Status {
		case importer.StatusOK:
			s.OK++
			for _, p := range r.Problems {
				if p.Warning {
					s.Warnings++
					break
				}
			}
		case importer.StatusProblem:
			s.Problem++
			for _, p := range r.Problems {
				if p.Code == "blacklist" {
					s.Blacklist++
					break
				}
			}
		case importer.StatusDuplicate:
			s.Duplicate++
		}
	}
	return s
}

func (ev evaluation) response(b batchDTO, kind importer.Kind) evalResponse {
	out := evalResponse{Batch: b, Summary: ev.summary(), Unknown: ev.unknown, Problems: []problemRow{}, Sample: []sampleRow{}}
	if out.Unknown == nil {
		out.Unknown = []importer.Unknown{}
	}
	names := func(refs []importer.Ref) map[int64]string {
		m := map[int64]string{}
		for _, r := range refs {
			m[r.ID] = r.Name
		}
		return m
	}
	cat, loc := names(ev.masters.Categories), names(ev.masters.Locations)
	origin := map[int64]string{}
	for _, o := range ev.masters.Origins {
		origin[o.ID] = o.Name
	}
	for _, r := range ev.results {
		if len(r.Problems) > 0 {
			if len(out.Problems) >= maxProblemsShown {
				out.ProblemsTruncated = true
			} else {
				out.Problems = append(out.Problems, problemRow{RowNo: r.RowNo, Status: r.Status, Problems: r.Problems})
			}
		}
		if r.Status == importer.StatusOK && len(out.Sample) < sampleRows {
			p := r.Parsed
			place := ""
			if kind == importer.Receipts && p.OriginID != nil {
				place = origin[*p.OriginID]
			} else if p.LocationID != nil {
				place = loc[*p.LocationID]
			}
			out.Sample = append(out.Sample, sampleRow{RowNo: r.RowNo, Date: p.TxDate.Format("2006-01-02"), TimeIn: p.TimeIn.In(timeutil.Location).Format("15:04"),
				Plate: p.PlateNo, Category: cat[p.CategoryID], Place: place, NetKg: p.NetKg})
		}
	}
	return out
}

// ---- endpoints --------------------------------------------------------------------------------

// Upload reads the file, stores its rows as a preview batch and returns the first evaluation.
func (h *ImportsHandler) Upload(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) || strings.Contains(err.Error(), "request body too large") {
			httpx.Error(w, http.StatusRequestEntityTooLarge, "File terlalu besar (maksimal 20 MB)")
		} else {
			httpx.Error(w, http.StatusBadRequest, "Permintaan tidak valid")
		}
		return
	}
	kind := importer.Kind(r.FormValue("kind"))
	if kind != importer.Receipts && kind != importer.Outputs {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "kind", "jenis impor harus receipts atau outputs")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "file", "file wajib diunggah")
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".xlsx") {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "file", "hanya file .xlsx yang didukung")
		return
	}
	data := make([]byte, 0, header.Size)
	buf := bytes.NewBuffer(data)
	if _, err := buf.ReadFrom(file); err != nil || buf.Len() > maxUploadBytes {
		httpx.FieldError(w, http.StatusRequestEntityTooLarge, "file", "file terlalu besar (maksimal 20 MB)")
		return
	}
	sum := sha256.Sum256(buf.Bytes())
	hash := hex.EncodeToString(sum[:])

	rows, err := importer.Parse(bytes.NewReader(buf.Bytes()), kind)
	if err != nil {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "file", err.Error())
		return
	}
	if len(rows) == 0 {
		httpx.FieldError(w, http.StatusUnprocessableEntity, "file", "tidak ada baris data di sheet "+importer.SheetName(kind))
		return
	}

	ctx := r.Context()
	var already *int64
	var prev int64
	if err := h.Pool.QueryRow(ctx, `SELECT id FROM import_batches WHERE file_hash = $1 AND kind = $2 AND status = 'imported' ORDER BY id DESC LIMIT 1`, hash, string(kind)).Scan(&prev); err == nil {
		already = &prev
	}

	var previous []previousImport
	prevRows, err := h.Pool.Query(ctx, `SELECT id, filename, imported_rows, skipped_rows, confirmed_at, file_hash = $1
		FROM import_batches WHERE kind = $2 AND status = 'imported' AND (file_hash = $1 OR filename = $3) ORDER BY id DESC`,
		hash, string(kind), header.Filename)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not check earlier imports")
		return
	}
	for prevRows.Next() {
		var pi previousImport
		if err := prevRows.Scan(&pi.ID, &pi.Filename, &pi.ImportedRows, &pi.SkippedRows, &pi.ConfirmedAt, &pi.SameContent); err != nil {
			prevRows.Close()
			httpx.Error(w, http.StatusInternalServerError, "could not check earlier imports")
			return
		}
		previous = append(previous, pi)
	}
	prevRows.Close()

	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not start the import")
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	// Unconfirmed previews are throw-away; clear the old ones so the table does not grow forever.
	if _, err := tx.Exec(ctx, `DELETE FROM import_batches WHERE status IN ('preview', 'cancelled') AND created_at < $1`, h.now().Add(-previewTTL)); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not start the import")
		return
	}
	var id int64
	if err := tx.QueryRow(ctx,
		`INSERT INTO import_batches (kind, filename, file_hash, total_rows, created_by) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		string(kind), header.Filename, hash, len(rows), actor.ID).Scan(&id); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not start the import")
		return
	}
	copyRows := make([][]any, len(rows))
	for i, row := range rows {
		raw, _ := json.Marshal(row.Cells)
		copyRows[i] = []any{id, row.RowNo, string(raw)}
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"import_rows"}, []string{"batch_id", "row_no", "raw"}, pgx.CopyFromRows(copyRows)); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not store the file rows")
		return
	}
	ev, err := h.evaluate(ctx, tx, kind, rows, nil)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not check the file")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not start the import")
		return
	}
	b, _, err := getBatch(ctx, h.Pool, id, false)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the import")
		return
	}
	resp := ev.response(b, kind)
	resp.AlreadyImportedBatch = already
	resp.PreviousImports = previous
	httpx.JSON(w, http.StatusCreated, resp)
}

type mappingInput struct {
	Mapping importer.Mapping `json:"mapping"`
}

func (h *ImportsHandler) loadPreview(w http.ResponseWriter, r *http.Request, q querier, forUpdate bool) (batchDTO, importer.Mapping, bool) {
	id, ok := parseID(r, w)
	if !ok {
		return batchDTO{}, nil, false
	}
	var in mappingInput
	if r.ContentLength != 0 && !httpx.Decode(w, r, &in) {
		return batchDTO{}, nil, false
	}
	b, _, err := getBatch(r.Context(), q, id, forUpdate)
	if err != nil {
		failTx(w, err, "could not load the import")
		return batchDTO{}, nil, false
	}
	return b, in.Mapping, true
}

// Evaluate re-checks a preview batch with the admin's value mapping, writing nothing.
func (h *ImportsHandler) Evaluate(w http.ResponseWriter, r *http.Request) {
	b, mapping, ok := h.loadPreview(w, r, h.Pool, false)
	if !ok {
		return
	}
	if b.Status != "preview" {
		httpx.Error(w, http.StatusConflict, "impor ini sudah selesai atau dibatalkan")
		return
	}
	rows, err := loadRawRows(r.Context(), h.Pool, b.ID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the file rows")
		return
	}
	ev, err := h.evaluate(r.Context(), h.Pool, importer.Kind(b.Kind), rows, mapping)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not check the file")
		return
	}
	httpx.JSON(w, http.StatusOK, ev.response(b, importer.Kind(b.Kind)))
}

// Confirm validates once more and writes every valid row in one transaction together with a single
// audit entry for the batch. Rows with problems and duplicates are skipped, never half-written.
func (h *ImportsHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	var in mappingInput
	if r.ContentLength != 0 && !httpx.Decode(w, r, &in) {
		return
	}

	var result evalResponse
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		ctx := r.Context()
		b, hash, err := getBatch(ctx, tx, id, true)
		if err != nil {
			return store.AuditEntry{}, err
		}
		if b.Status != "preview" {
			return store.AuditEntry{}, errConflict("impor ini sudah selesai atau dibatalkan")
		}
		kind := importer.Kind(b.Kind)
		rows, err := loadRawRows(ctx, tx, id)
		if err != nil {
			return store.AuditEntry{}, err
		}
		ev, err := h.evaluate(ctx, tx, kind, rows, in.Mapping)
		if err != nil {
			return store.AuditEntry{}, err
		}
		sum := ev.summary()
		if sum.OK == 0 {
			return store.AuditEntry{}, errUnprocessable("tidak ada baris yang bisa diimpor (semua bermasalah atau sudah ada)")
		}

		if err := insertImported(ctx, tx, kind, ev.results, id, actor.ID); err != nil {
			return store.AuditEntry{}, err
		}
		skipped := sum.Total - sum.OK
		if _, err := tx.Exec(ctx, `UPDATE import_batches SET status = 'imported', imported_rows = $1, skipped_rows = $2, confirmed_at = now() WHERE id = $3`, sum.OK, skipped, id); err != nil {
			return store.AuditEntry{}, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM import_rows WHERE batch_id = $1`, id); err != nil { // raw rows are only needed while previewing
			return store.AuditEntry{}, err
		}
		b, _, err = getBatch(ctx, tx, id, false)
		if err != nil {
			return store.AuditEntry{}, err
		}
		result = ev.response(b, kind)
		return store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: "import_batches", EntityID: strconv.FormatInt(id, 10),
			New: map[string]any{"kind": b.Kind, "filename": b.Filename, "file_hash": hash, "total_rows": sum.Total, "imported_rows": sum.OK,
				"problem_rows": sum.Problem, "duplicate_rows": sum.Duplicate}}, nil
	})
	if err != nil {
		var ce *clientError
		if errors.As(err, &ce) {
			httpx.Error(w, ce.status, ce.msg)
			return
		}
		failTx(w, err, "could not import the file")
		return
	}
	httpx.JSON(w, http.StatusOK, result)
}

type clientError struct {
	status int
	msg    string
}

func (e *clientError) Error() string    { return e.msg }
func errConflict(msg string) error      { return &clientError{http.StatusConflict, msg} }
func errUnprocessable(msg string) error { return &clientError{http.StatusUnprocessableEntity, msg} }

func insertImported(ctx context.Context, tx pgx.Tx, kind importer.Kind, results []importer.RowResult, batchID, userID int64) error {
	var queue []*importer.Parsed
	table := map[bool]string{true: "receipts", false: "outputs"}[kind == importer.Receipts]
	flush := func() error {
		if len(queue) == 0 {
			return nil
		}
		batch := &pgx.Batch{}
		for _, p := range queue {
			if kind == importer.Receipts {
				batch.Queue(`INSERT INTO receipts (tx_date, shift, category_id, vehicle_type_id, plate_no, door_no, region_id, origin_id,
				   time_in, time_out, duration_min, weight_in_kg, weight_out_kg, net_kg, note, location_id, operator_in, operator_out, created_by, import_batch_id)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20) RETURNING id`,
					p.TxDate, p.Shift, p.CategoryID, p.VehicleTypeID, p.PlateNo, p.DoorNo, p.RegionID, p.OriginID,
					p.TimeIn, p.TimeOut, p.DurationMin, p.WeightInKg, p.WeightOutKg, p.NetKg, p.Note, p.LocationID, p.OperatorIn, p.OperatorOut, userID, batchID)
			} else {
				batch.Queue(`INSERT INTO outputs (tx_date, shift, category_id, plate_no, driver_id, location_id, line_id,
				   time_in, time_out, duration_min, weight_in_kg, weight_out_kg, net_kg, receipt_no, shipper_name, note, operator_in, operator_out, created_by, import_batch_id)
				 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20) RETURNING id`,
					p.TxDate, p.Shift, p.CategoryID, p.PlateNo, p.DriverID, p.LocationID, p.LineID,
					p.TimeIn, p.TimeOut, p.DurationMin, p.WeightInKg, p.WeightOutKg, p.NetKg, p.ReceiptNo, p.ShipperName, p.Note, p.OperatorIn, p.OperatorOut, userID, batchID)
			}
		}
		br := tx.SendBatch(ctx, batch)
		ids := make([]int64, len(queue))
		for i := range queue {
			if err := br.QueryRow().Scan(&ids[i]); err != nil {
				br.Close()
				return err
			}
		}
		if err := br.Close(); err != nil {
			return err
		}
		// One audit row per imported transaction, so its history and the Audit Log show where it came
		// from and with which values (the batch row alone says nothing about individual rows).
		audit := &pgx.Batch{}
		for i, p := range queue {
			vals, _ := json.Marshal(importedAuditValues(p, batchID))
			audit.Queue(`INSERT INTO audit_logs (user_id, action, entity, entity_id, new_values, reason) VALUES ($1, 'create', $2, $3, $4, $5)`,
				userID, table, strconv.FormatInt(ids[i], 10), vals, "impor batch "+strconv.FormatInt(batchID, 10))
		}
		ar := tx.SendBatch(ctx, audit)
		for range queue {
			if _, err := ar.Exec(); err != nil {
				ar.Close()
				return err
			}
		}
		queue = queue[:0]
		return ar.Close()
	}
	for _, res := range results {
		if res.Status != importer.StatusOK {
			continue
		}
		queue = append(queue, res.Parsed)
		if len(queue) >= insertChunk {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

// Cancel discards a preview. It is audited like the confirmation it replaces.
func (h *ImportsHandler) Cancel(w http.ResponseWriter, r *http.Request) {
	actor := middleware.CurrentUser(r.Context())
	id, ok := parseID(r, w)
	if !ok {
		return
	}
	err := store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		var kind, filename string
		if err := tx.QueryRow(r.Context(), `UPDATE import_batches SET status = 'cancelled' WHERE id = $1 AND status = 'preview' RETURNING kind, filename`, id).Scan(&kind, &filename); err != nil {
			return store.AuditEntry{}, err
		}
		if _, err := tx.Exec(r.Context(), `DELETE FROM import_rows WHERE batch_id = $1`, id); err != nil {
			return store.AuditEntry{}, err
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "delete", Entity: "import_batches", EntityID: strconv.FormatInt(id, 10),
			Old: map[string]any{"kind": kind, "filename": filename, "status": "preview"}, New: map[string]any{"status": "cancelled"}}, nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "tidak ada pratinjau impor dengan id ini")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not cancel the import")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "cancelled"})
}

// List returns the most recent import batches.
func (h *ImportsHandler) List(w http.ResponseWriter, r *http.Request) {
	rows, err := h.Pool.Query(r.Context(),
		`SELECT b.id, b.kind, b.filename, b.status, b.total_rows, b.imported_rows, b.skipped_rows, u.full_name, b.created_at, b.confirmed_at
		 FROM import_batches b JOIN users u ON u.id = b.created_by
		 WHERE b.status = 'imported' ORDER BY b.id DESC LIMIT 100`)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the import history")
		return
	}
	defer rows.Close()
	out := []batchDTO{}
	for rows.Next() {
		var b batchDTO
		if err := rows.Scan(&b.ID, &b.Kind, &b.Filename, &b.Status, &b.TotalRows, &b.ImportedRows, &b.SkippedRows, &b.CreatedByName, &b.CreatedAt, &b.ConfirmedAt); err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load the import history")
			return
		}
		b.CreatedAt = b.CreatedAt.In(timeutil.Location)
		out = append(out, b)
	}
	httpx.JSON(w, http.StatusOK, out)
}

// Problems returns the rows that will not be imported as a CSV (opens in Excel; UTF-8 with a BOM),
// so the file can be corrected and uploaded again.
func (h *ImportsHandler) Problems(w http.ResponseWriter, r *http.Request) {
	b, mapping, ok := h.loadPreview(w, r, h.Pool, false)
	if !ok {
		return
	}
	if b.Status != "preview" {
		httpx.Error(w, http.StatusConflict, "laporan hanya tersedia untuk impor yang belum dikonfirmasi")
		return
	}
	rows, err := loadRawRows(r.Context(), h.Pool, b.ID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load the file rows")
		return
	}
	ev, err := h.evaluate(r.Context(), h.Pool, importer.Kind(b.Kind), rows, mapping)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not check the file")
		return
	}
	byRow := map[int]importer.RawRow{}
	for _, row := range rows {
		byRow[row.RowNo] = row
	}

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF")
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"Baris", "Status", "Kolom", "Masalah", "Jenis", "Plat Kendaraan", "Tanggal", "Masuk", "Keluar", "Berat Masuk", "Berat Keluar"})
	for _, res := range ev.results {
		if res.Status == importer.StatusOK && len(res.Problems) == 0 {
			continue
		}
		raw := byRow[res.RowNo].Cells
		for _, p := range res.Problems {
			kind := "masalah"
			if p.Warning {
				kind = "peringatan"
			}
			_ = cw.Write([]string{strconv.Itoa(res.RowNo), res.Status, csvSafe(p.Column), csvSafe(p.Message), kind,
				csvSafe(raw["plat kendaraan"]), csvSafe(raw["tanggal"]), csvSafe(raw["masuk"]), csvSafe(raw["keluar"]), csvSafe(raw["berat masuk"]), csvSafe(raw["berat keluar"])})
		}
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="masalah-impor-%d.csv"`, b.ID))
	_, _ = w.Write(buf.Bytes())
}

// csvSafe stops a spreadsheet from running an uploaded cell as a formula: Excel evaluates a cell that
// starts with = + - @ (or a tab or carriage return), so such text gets a leading apostrophe.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// importedAuditValues is what an imported row's audit entry records: the values that were written.
func importedAuditValues(p *importer.Parsed, batchID int64) map[string]any {
	return map[string]any{
		"tx_date": p.TxDate.Format("2006-01-02"), "shift": p.Shift, "category_id": p.CategoryID, "plate_no": p.PlateNo,
		"time_in": p.TimeIn.In(timeutil.Location).Format(time.RFC3339), "time_out": p.TimeOut.In(timeutil.Location).Format(time.RFC3339),
		"duration_min": p.DurationMin, "weight_in_kg": p.WeightInKg, "weight_out_kg": p.WeightOutKg, "net_kg": p.NetKg,
		"location_id": p.LocationID, "import_batch_id": batchID,
	}
}
