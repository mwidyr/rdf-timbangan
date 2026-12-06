package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"timbangan/internal/httpx"
	"timbangan/internal/middleware"
	"timbangan/internal/store"
)

// MasterHandler serves every master-data table through one set of endpoints
// (/api/master/{kind}). The tables share id, name, is_active and sort_order; each kind adds a few
// typed extra columns, declared in masterKinds below. Rows are never deleted, only deactivated, so
// transactions keep their references (docs/03-data-model.md).
type MasterHandler struct {
	Pool *pgxpool.Pool
}

type extraType int

const (
	extraBool extraType = iota
	extraEnum
	extraRegionRef
)

type extraCol struct {
	Name string
	Type extraType
	Enum []string // allowed values for extraEnum
}

type masterKind struct {
	Table  string
	Extras []extraCol
}

var masterKinds = map[string]masterKind{
	"regions": {Table: "regions"},
	"origins": {Table: "origins", Extras: []extraCol{
		{Name: "region_id", Type: extraRegionRef},
		{Name: "kind", Type: extraEnum, Enum: []string{"kecamatan", "tps3r", "facility", "blacklist"}},
	}},
	"receipt-categories": {Table: "receipt_categories", Extras: []extraCol{
		{Name: "counts_as_waste_in", Type: extraBool},
		{Name: "plant", Type: extraEnum, Enum: []string{"msw", "lfw", "umum"}},
	}},
	"output-categories": {Table: "output_categories", Extras: []extraCol{
		{Name: "flow", Type: extraEnum, Enum: []string{"production", "residue", "dual_process", "movement"}},
		{Name: "plant", Type: extraEnum, Enum: []string{"msw", "lfw", "umum"}},
	}},
	"vehicle-types":    {Table: "vehicle_types"},
	"drivers":          {Table: "drivers", Extras: []extraCol{{Name: "is_internal", Type: extraBool}}},
	"production-lines": {Table: "production_lines"},
	"locations": {Table: "locations", Extras: []extraCol{
		{Name: "is_storage", Type: extraBool},
		{Name: "is_offtaker", Type: extraBool},
	}},
}

const maxNameLength = 100

// normalizeName trims and collapses runs of whitespace, so a name typed with stray spaces cannot
// become a near-duplicate of an existing one.
func normalizeName(s string) string { return strings.Join(strings.Fields(s), " ") }

func (h *MasterHandler) kind(w http.ResponseWriter, r *http.Request) (string, masterKind, bool) {
	slug := chi.URLParam(r, "kind")
	k, ok := masterKinds[slug]
	if !ok {
		httpx.Error(w, http.StatusNotFound, "unknown master data type")
	}
	return slug, k, ok
}

func (k masterKind) selectList() string {
	cols := []string{"id", "name", "is_active", "sort_order"}
	for _, e := range k.Extras {
		cols = append(cols, e.Name)
	}
	return strings.Join(cols, ", ")
}

// scanRow reads one row selected with selectList into a JSON-ready map.
func (k masterKind) scanRow(row pgx.Row) (map[string]any, error) {
	var (
		id     int64
		name   string
		active bool
		sort   int
	)
	dest := []any{&id, &name, &active, &sort}
	vals := make([]any, len(k.Extras))
	for i, e := range k.Extras {
		switch e.Type {
		case extraBool:
			vals[i] = new(bool)
		case extraEnum:
			vals[i] = new(string)
		case extraRegionRef:
			vals[i] = new(*int64)
		}
		dest = append(dest, vals[i])
	}
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	m := map[string]any{"id": id, "name": name, "is_active": active, "sort_order": sort}
	for i, e := range k.Extras {
		switch p := vals[i].(type) {
		case *bool:
			m[e.Name] = *p
		case *string:
			m[e.Name] = *p
		case **int64:
			// Dereference so old/new comparison in the audit diff compares values, not pointers.
			if *p != nil {
				m[e.Name] = **p
			} else {
				m[e.Name] = nil
			}
		}
	}
	return m, nil
}

// List returns the rows of one master table, active ones first. Everyone who is logged in may read
// them: operators fill dropdowns from this and dashboards filter by it.
func (h *MasterHandler) List(w http.ResponseWriter, r *http.Request) {
	_, k, ok := h.kind(w, r)
	if !ok {
		return
	}
	q := "SELECT " + k.selectList() + " FROM " + k.Table
	if r.URL.Query().Get("include_inactive") != "true" {
		q += " WHERE is_active"
	}
	q += " ORDER BY sort_order, name"
	rows, err := h.Pool.Query(r.Context(), q)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not load master data")
		return
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		m, err := k.scanRow(rows)
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not load master data")
			return
		}
		out = append(out, m)
	}
	httpx.JSON(w, http.StatusOK, out)
}

// parsedInput is a validated create/update body: the column values to write, keyed by column.
type parsedInput struct {
	cols map[string]any
}

type fieldProblem struct{ field, msg string }

func (e fieldProblem) Error() string { return e.msg }

// parseBody validates a JSON body against the kind's schema. Unknown keys are rejected so a typo
// cannot silently do nothing.
func (k masterKind) parseBody(raw map[string]json.RawMessage, creating bool) (parsedInput, error) {
	out := parsedInput{cols: map[string]any{}}
	allowed := map[string]bool{"name": true, "sort_order": true, "is_active": true}
	for _, e := range k.Extras {
		allowed[e.Name] = true
	}
	for key := range raw {
		if !allowed[key] || (creating && key == "is_active") {
			return out, fieldProblem{key, "field not allowed: " + key}
		}
	}

	if v, ok := raw["name"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return out, fieldProblem{"name", "nama harus berupa teks"}
		}
		s = normalizeName(s)
		if s == "" {
			return out, fieldProblem{"name", "nama wajib diisi"}
		}
		if utf8.RuneCountInString(s) > maxNameLength {
			return out, fieldProblem{"name", fmt.Sprintf("nama maksimal %d karakter", maxNameLength)}
		}
		out.cols["name"] = s
	} else if creating {
		return out, fieldProblem{"name", "nama wajib diisi"}
	}
	if v, ok := raw["sort_order"]; ok {
		var n int
		if err := json.Unmarshal(v, &n); err != nil {
			return out, fieldProblem{"sort_order", "urutan harus berupa angka"}
		}
		out.cols["sort_order"] = n
	}
	if v, ok := raw["is_active"]; ok {
		var b bool
		if err := json.Unmarshal(v, &b); err != nil {
			return out, fieldProblem{"is_active", "is_active harus true atau false"}
		}
		out.cols["is_active"] = b
	}
	for _, e := range k.Extras {
		v, ok := raw[e.Name]
		if !ok {
			continue
		}
		switch e.Type {
		case extraBool:
			var b bool
			if err := json.Unmarshal(v, &b); err != nil {
				return out, fieldProblem{e.Name, e.Name + " harus true atau false"}
			}
			out.cols[e.Name] = b
		case extraEnum:
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return out, fieldProblem{e.Name, e.Name + " tidak valid"}
			}
			valid := false
			for _, allowedVal := range e.Enum {
				valid = valid || allowedVal == s
			}
			if !valid {
				return out, fieldProblem{e.Name, e.Name + " tidak dikenal: " + s}
			}
			out.cols[e.Name] = s
		case extraRegionRef:
			var id *int64
			if err := json.Unmarshal(v, &id); err != nil {
				return out, fieldProblem{e.Name, "wilayah tidak valid"}
			}
			out.cols[e.Name] = id // nil = no region assigned yet
		}
	}
	return out, nil
}

func (h *MasterHandler) writeProblem(w http.ResponseWriter, err error) bool {
	var fp fieldProblem
	if errors.As(err, &fp) {
		httpx.FieldError(w, http.StatusUnprocessableEntity, fp.field, fp.msg)
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			httpx.FieldError(w, http.StatusConflict, "name", "nama sudah ada (huruf besar/kecil dianggap sama)")
			return true
		case "23503":
			httpx.FieldError(w, http.StatusUnprocessableEntity, "region_id", "wilayah tidak ditemukan")
			return true
		}
	}
	return false
}

func (h *MasterHandler) Create(w http.ResponseWriter, r *http.Request) {
	slug, k, ok := h.kind(w, r)
	if !ok {
		return
	}
	actor := middleware.CurrentUser(r.Context())
	var raw map[string]json.RawMessage
	if !httpx.Decode(w, r, &raw) {
		return
	}
	in, err := k.parseBody(raw, true)
	if err != nil {
		h.writeProblem(w, err)
		return
	}

	var created map[string]any
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		if _, has := in.cols["sort_order"]; !has {
			var next int
			if err := tx.QueryRow(r.Context(), "SELECT COALESCE(MAX(sort_order), 0) + 1 FROM "+k.Table).Scan(&next); err != nil {
				return store.AuditEntry{}, err
			}
			in.cols["sort_order"] = next
		}
		names, placeholders, args := []string{}, []string{}, []any{}
		for col, v := range in.cols {
			names = append(names, col)
			args = append(args, v)
			placeholders = append(placeholders, "$"+strconv.Itoa(len(args)))
		}
		row := tx.QueryRow(r.Context(),
			"INSERT INTO "+k.Table+" ("+strings.Join(names, ", ")+") VALUES ("+strings.Join(placeholders, ", ")+") RETURNING "+k.selectList(), args...)
		m, err := k.scanRow(row)
		if err != nil {
			return store.AuditEntry{}, err
		}
		created = m
		return store.AuditEntry{UserID: &actor.ID, Action: "create", Entity: slug, EntityID: fmt.Sprint(m["id"]), New: m}, nil
	})
	if err != nil {
		if !h.writeProblem(w, err) {
			httpx.Error(w, http.StatusInternalServerError, "could not create the entry")
		}
		return
	}
	httpx.JSON(w, http.StatusCreated, created)
}

func (h *MasterHandler) Update(w http.ResponseWriter, r *http.Request) {
	slug, k, ok := h.kind(w, r)
	if !ok {
		return
	}
	actor := middleware.CurrentUser(r.Context())
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "entry not found")
		return
	}
	var raw map[string]json.RawMessage
	if !httpx.Decode(w, r, &raw) {
		return
	}
	if len(raw) == 0 {
		httpx.Error(w, http.StatusBadRequest, "nothing to update")
		return
	}
	in, err := k.parseBody(raw, false)
	if err != nil {
		h.writeProblem(w, err)
		return
	}

	var updated map[string]any
	err = store.WithAudit(r.Context(), h.Pool, func(tx pgx.Tx) (store.AuditEntry, error) {
		before, err := k.scanRow(tx.QueryRow(r.Context(), "SELECT "+k.selectList()+" FROM "+k.Table+" WHERE id = $1 FOR UPDATE", id))
		if err != nil {
			return store.AuditEntry{}, err
		}
		sets, args := []string{}, []any{}
		for col, v := range in.cols {
			args = append(args, v)
			sets = append(sets, col+" = $"+strconv.Itoa(len(args)))
		}
		args = append(args, id)
		after, err := k.scanRow(tx.QueryRow(r.Context(),
			"UPDATE "+k.Table+" SET "+strings.Join(sets, ", ")+" WHERE id = $"+strconv.Itoa(len(args))+" RETURNING "+k.selectList(), args...))
		if err != nil {
			return store.AuditEntry{}, err
		}
		updated = after
		oldVals, newVals := map[string]any{}, map[string]any{}
		for key, nv := range after {
			if fmt.Sprint(before[key]) != fmt.Sprint(nv) {
				oldVals[key], newVals[key] = before[key], nv
			}
		}
		return store.AuditEntry{UserID: &actor.ID, Action: "update", Entity: slug, EntityID: strconv.FormatInt(id, 10),
			Old: oldVals, New: newVals}, nil
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.Error(w, http.StatusNotFound, "entry not found")
			return
		}
		if !h.writeProblem(w, err) {
			httpx.Error(w, http.StatusInternalServerError, "could not update the entry")
		}
		return
	}
	httpx.JSON(w, http.StatusOK, updated)
}
