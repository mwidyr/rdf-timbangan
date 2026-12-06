package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"timbangan/internal/editrules"
	"timbangan/internal/httpx"
	"timbangan/internal/timeutil"
	"timbangan/internal/weighing"
)

// querier is satisfied by pgx.Tx and *pgxpool.Pool.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Verification statuses of a transaction (docs/01-client-requirements.md).
var verificationStatuses = []string{"belum_diverifikasi", "benar", "beda"}

func validVerification(s string) bool {
	for _, v := range verificationStatuses {
		if v == s {
			return true
		}
	}
	return false
}

// refCheck makes sure a referenced master row exists and is active. A reference that is unchanged
// from the stored row is accepted even when the row was deactivated since (old data stays editable).
func refCheck(ctx context.Context, q querier, table, field string, id int64, current *int64) error {
	var active bool
	if err := q.QueryRow(ctx, "SELECT is_active FROM "+table+" WHERE id = $1", id).Scan(&active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &weighing.Problem{Field: field, Message: "pilihan tidak ditemukan"}
		}
		return err
	}
	if !active && (current == nil || *current != id) {
		return &weighing.Problem{Field: field, Message: "pilihan sudah dinonaktifkan"}
	}
	return nil
}

func optRef(ctx context.Context, q querier, table, field string, id *int64, current *int64) error {
	if id == nil {
		return nil
	}
	return refCheck(ctx, q, table, field, *id, current)
}

// writeProblem turns a validation problem into a 422 with the field; returns false for other errors.
func writeProblem(w http.ResponseWriter, err error) bool {
	if p, ok := weighing.AsProblem(err); ok {
		httpx.FieldError(w, http.StatusUnprocessableEntity, p.Field, p.Message)
		return true
	}
	return false
}

// decideEdit converts an edit-rule decision into an HTTP answer. It returns true when the caller
// may proceed.
func decideEdit(w http.ResponseWriter, d editrules.Decision, what string) bool {
	switch d {
	case editrules.Allowed:
		return true
	case editrules.NeedsRequest:
		httpx.NeedsRequest(w, "di luar batas waktu "+what+"; ajukan permohonan edit untuk melanjutkan")
	case editrules.TooOldToCreate:
		httpx.Error(w, http.StatusForbidden, "data lama hanya dapat dimasukkan oleh SPV atau Pengawas")
	case editrules.BeyondLimit:
		httpx.Error(w, http.StatusForbidden, "data ini sudah lewat H+5; hubungi SPV atau Pengawas untuk "+what)
	default:
		httpx.Error(w, http.StatusForbidden, "peran Anda tidak dapat "+what)
	}
	return false
}

// ---- list helpers -------------------------------------------------------------------------------

// filter accumulates WHERE conditions with numbered placeholders.
type filter struct {
	conds []string
	args  []any
}

func (f *filter) add(cond string, arg any) {
	f.args = append(f.args, arg)
	f.conds = append(f.conds, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(f.args))))
}

func (f filter) clone() filter {
	return filter{conds: append([]string{}, f.conds...), args: append([]any{}, f.args...)}
}

func (f *filter) where() string {
	if len(f.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(f.conds, " AND ")
}

// intParam reads an optional integer query parameter; ok=false means "not given".
func intParam(r *http.Request, name string) (int64, bool, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, false, &weighing.Problem{Field: name, Message: name + " harus berupa angka"}
	}
	return n, true, nil
}

func dateParam(r *http.Request, name string) (string, bool, error) {
	v := r.URL.Query().Get(name)
	if v == "" {
		return "", false, nil
	}
	if _, err := time.Parse("2006-01-02", v); err != nil {
		return "", false, &weighing.Problem{Field: name, Message: name + " harus berformat YYYY-MM-DD"}
	}
	return v, true, nil
}

// applyCommonFilters adds the filters every transaction list shares. `alias` is the table alias and
// `searchCol` the second column (besides the plate) that the free-text search looks at.
func applyCommonFilters(r *http.Request, f *filter, alias, searchCol string) error {
	if v, ok, err := dateParam(r, "date_from"); err != nil {
		return err
	} else if ok {
		f.add(alias+".tx_date >= ?::date", v)
	}
	if v, ok, err := dateParam(r, "date_to"); err != nil {
		return err
	} else if ok {
		f.add(alias+".tx_date <= ?::date", v)
	}
	if v, ok, err := intParam(r, "shift"); err != nil {
		return err
	} else if ok {
		f.add(alias+".shift = ?", v)
	}
	if v, ok, err := intParam(r, "category_id"); err != nil {
		return err
	} else if ok {
		f.add(alias+".category_id = ?", v)
	}
	if s := r.URL.Query().Get("status"); s != "" {
		if !validVerification(s) {
			return &weighing.Problem{Field: "status", Message: "status verifikasi tidak dikenal"}
		}
		f.add(alias+".verification_status = ?", s)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		f.add("("+alias+".plate_no ILIKE ? ESCAPE '\\' OR "+alias+"."+searchCol+" ILIKE ? ESCAPE '\\')", "%"+escapeLike(q)+"%")
	}
	return nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	return strings.ReplaceAll(s, `_`, `\_`)
}

// Page is the pagination of a list request.
type Page struct {
	Number, Size int
}

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

func pageParams(r *http.Request) Page {
	p := Page{Number: 1, Size: defaultPageSize}
	if n, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && n > 0 {
		p.Number = n
	}
	if n, err := strconv.Atoi(r.URL.Query().Get("page_size")); err == nil && n > 0 {
		p.Size = n
	}
	if p.Size > maxPageSize {
		p.Size = maxPageSize
	}
	return p
}

func (p Page) offset() int { return (p.Number - 1) * p.Size }

// ListResponse is the shape of every transaction list.
type ListResponse struct {
	Items    any     `json:"items"`
	Total    int     `json:"total"`
	Page     int     `json:"page"`
	PageSize int     `json:"page_size"`
	Summary  Summary `json:"summary"`
}

// Summary totals the whole filtered set (not just the current page).
type Summary struct {
	Count int `json:"count"`
	NetKg int `json:"net_kg"`
}

// ---- audit diff ---------------------------------------------------------------------------------

// toMap converts a DTO to a generic map via its JSON form.
func toMap(v any) map[string]any {
	b, _ := json.Marshal(v)
	m := map[string]any{}
	_ = json.Unmarshal(b, &m)
	return m
}

// diff returns the old and new values of the fields that differ, ignoring bookkeeping timestamps.
func diff(before, after map[string]any) (oldVals, newVals map[string]any) {
	oldVals, newVals = map[string]any{}, map[string]any{}
	for k, nv := range after {
		if k == "updated_at" {
			continue
		}
		if !reflect.DeepEqual(before[k], nv) {
			oldVals[k], newVals[k] = before[k], nv
		}
	}
	return
}

func parseID(r *http.Request, w http.ResponseWriter) (int64, bool) {
	id, err := strconv.ParseInt(chiParam(r, "id"), 10, 64)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "data tidak ditemukan")
		return 0, false
	}
	return id, true
}

// clock returns the handler's clock, defaulting to the real time.
func clock(now func() time.Time) time.Time {
	if now != nil {
		return now()
	}
	return time.Now()
}

func fmtDate(t time.Time) string { return timeutil.DateOf(t).Format("2006-01-02") }

// resetVerification sends a verified transaction back to "belum_diverifikasi" when an edit changed
// its data, so a "benar" mark never vouches for numbers nobody checked. It adds the status change to
// the audit diff and returns true when it reset the row.
func resetVerification(ctx context.Context, tx pgx.Tx, table string, id int64, current string, oldVals, newVals map[string]any) (bool, error) {
	if len(oldVals) == 0 || current == "belum_diverifikasi" {
		return false, nil
	}
	if _, err := tx.Exec(ctx, "UPDATE "+table+" SET verification_status = 'belum_diverifikasi' WHERE id = $1", id); err != nil {
		return false, err
	}
	oldVals["verification_status"], newVals["verification_status"] = current, "belum_diverifikasi"
	return true, nil
}

// orderClause builds the ORDER BY of a transaction list from ?sort= and ?dir=. Only the columns in
// `cols` can be sorted on (the value goes into the SQL text, so it is never taken from the request);
// the entry time and id always break ties so paging stays stable.
func orderClause(r *http.Request, cols map[string]string, timeCol, idCol string) (string, error) {
	sort, dir := r.URL.Query().Get("sort"), strings.ToLower(r.URL.Query().Get("dir"))
	if sort == "" {
		return " ORDER BY " + timeCol + " DESC, " + idCol + " DESC", nil
	}
	col, ok := cols[sort]
	if !ok {
		return "", &weighing.Problem{Field: "sort", Message: "sort harus time_in, shift, atau category"}
	}
	switch dir {
	case "", "asc":
		dir = "ASC"
	case "desc":
		dir = "DESC"
	default:
		return "", &weighing.Problem{Field: "dir", Message: "dir harus asc atau desc"}
	}
	return " ORDER BY " + col + " " + dir + ", " + timeCol + " DESC, " + idCol + " DESC", nil
}
