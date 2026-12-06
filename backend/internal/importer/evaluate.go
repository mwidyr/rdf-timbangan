package importer

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"timbangan/internal/weighing"
)

// Ref is one master-data row as the importer needs it.
type Ref struct {
	ID     int64
	Name   string
	Active bool
}

// OriginRef is an origin with its region and kind.
type OriginRef struct {
	Ref
	RegionID *int64
	Kind     string
}

// Masters is a snapshot of the master data, loaded once per evaluation. Categories holds the
// receipt categories for a receipts import and the output categories for an outputs import.
type Masters struct {
	Categories   []Ref
	VehicleTypes []Ref
	Regions      []Ref
	Origins      []OriginRef
	Locations    []Ref
	Drivers      []Ref
	Lines        []Ref
}

// Mapping is the admin's decision for values the importer could not match:
// field -> match key -> master id (nil = leave the field empty). Fields: category, vehicle_type,
// region, origin, location, driver, line.
type Mapping map[string]map[string]*int64

// Problem is something wrong (or worth a warning) about one row.
type Problem struct {
	Field   string `json:"field"`
	Column  string `json:"column"`
	Message string `json:"message"`
	Warning bool   `json:"warning,omitempty"`
	// Code names a problem the UI treats specially (currently "blacklist").
	Code string `json:"code,omitempty"`
}

// Unknown is a value that matched no master row, with the number of rows that use it. The admin
// maps it to an existing row (or to nothing) before confirming.
type Unknown struct {
	Field string `json:"field"`
	Key   string `json:"key"`
	Value string `json:"value"`
	Count int    `json:"count"`
}

// Row statuses.
const (
	StatusOK        = "ok"
	StatusProblem   = "problem"
	StatusDuplicate = "duplicate"
)

// Parsed is a fully resolved, ready-to-insert row.
type Parsed struct {
	TxDate        time.Time
	Shift         int
	DurationMin   int
	NetKg         int
	TimeIn        time.Time
	TimeOut       time.Time
	WeightInKg    int
	WeightOutKg   int
	CategoryID    int64
	VehicleTypeID *int64
	RegionID      *int64
	OriginID      *int64
	LocationID    *int64
	DriverID      *int64
	LineID        *int64
	PlateNo       string
	DoorNo        string
	Note          string
	ReceiptNo     string
	ShipperName   string
	OperatorIn    string
	OperatorOut   string
}

// RowResult is the verdict on one spreadsheet row.
type RowResult struct {
	RowNo    int
	Status   string
	Problems []Problem
	Parsed   *Parsed
}

// Options carries the clock and the transactions that already exist (to detect duplicates).
type Options struct {
	Now time.Time
	// Existing holds DupKey values of rows already in the database for the file's date range.
	Existing map[string]bool
}

// DupKey identifies "the same weighing": same entry moment, same vehicle and same weights.
func DupKey(timeIn time.Time, plate string, weightIn, weightOut int) string {
	return fmt.Sprintf("%d|%s|%d|%d", timeIn.Unix(), plate, weightIn, weightOut)
}

const maxOperatorLength = 100

// maxMidnightStay is the longest stay that still counts as a truck leaving after midnight.
const maxMidnightStay = 6 * time.Hour

type resolver struct {
	field    string // mapping/unknown field name
	column   string // header shown to the user
	required bool
	byKey    map[string]Ref
	byID     map[int64]Ref
	mapping  map[string]*int64
	unknown  map[string]*Unknown
}

func newResolver(field, column string, required bool, refs []Ref, mapping Mapping, unknown map[string]*Unknown) *resolver {
	r := &resolver{field: field, column: column, required: required, byKey: map[string]Ref{}, byID: map[int64]Ref{}, mapping: mapping[field], unknown: unknown}
	for _, ref := range refs {
		r.byID[ref.ID] = ref
		k := matchKey(ref.Name)
		// Prefer an active row when two rows share a key.
		if old, ok := r.byKey[k]; !ok || (!old.Active && ref.Active) {
			r.byKey[k] = ref
		}
	}
	return r
}

// resolve turns the cell text into a master id. Problems are appended to *probs.
func (r *resolver) resolve(raw string, probs *[]Problem) *int64 {
	add := func(msg string) { *probs = append(*probs, Problem{Field: r.field, Column: r.column, Message: msg}) }
	raw = cleanText(raw)
	key := matchKey(raw)
	if key == "" { // empty, or only punctuation such as "-"
		if r.required {
			add(r.column + " wajib diisi")
		}
		return nil
	}
	if v, ok := r.mapping[key]; ok {
		if v == nil {
			if r.required {
				add(r.column + " wajib diisi")
			}
			return nil
		}
		ref, ok := r.byID[*v]
		if !ok || !ref.Active {
			add(fmt.Sprintf("pemetaan untuk %q mengarah ke pilihan yang tidak ada atau nonaktif", raw))
			return nil
		}
		id := ref.ID
		return &id
	}
	ref, ok := r.byKey[key]
	if !ok {
		u := r.unknown[r.field+"|"+key]
		if u == nil {
			u = &Unknown{Field: r.field, Key: key, Value: raw}
			r.unknown[r.field+"|"+key] = u
		}
		u.Count++
		add(fmt.Sprintf("%s tidak dikenal: %q", r.column, raw))
		return nil
	}
	if !ref.Active {
		add(fmt.Sprintf("%s %q sudah dinonaktifkan", r.column, raw))
		return nil
	}
	id := ref.ID
	return &id
}

// Evaluate checks every row against the master data and the weighing rules and returns one verdict
// per row, plus the distinct unmatched values. It writes nothing.
func Evaluate(kind Kind, rows []RawRow, m Masters, mapping Mapping, opt Options) ([]RowResult, []Unknown) {
	unknown := map[string]*Unknown{}
	if mapping == nil {
		mapping = Mapping{}
	}
	isReceipt := kind == Receipts
	category := newResolver("category", "Jenis_Produk", true, m.Categories, mapping, unknown)
	vehicle := newResolver("vehicle_type", "Jenis Kendaraan", false, m.VehicleTypes, mapping, unknown)
	region := newResolver("region", "Wilayah Kota", false, m.Regions, mapping, unknown)
	location := newResolver("location", "Lokasi Tujuan", !isReceipt, m.Locations, mapping, unknown)
	driver := newResolver("driver", "Pengemudi", false, m.Drivers, mapping, unknown)
	line := newResolver("line", "Line", false, m.Lines, mapping, unknown)

	originRefs := make([]Ref, len(m.Origins))
	originByID := map[int64]OriginRef{}
	for i, o := range m.Origins {
		originRefs[i] = o.Ref
		originByID[o.ID] = o
	}
	origin := newResolver("origin", "Kecamatan", false, originRefs, mapping, unknown)

	seen := map[string]bool{}
	results := make([]RowResult, 0, len(rows))
	for _, row := range rows {
		res := RowResult{RowNo: row.RowNo}
		c := row.Cells
		var probs []Problem
		add := func(field, column, msg string, warning bool) {
			probs = append(probs, Problem{Field: field, Column: column, Message: upperFirst(msg), Warning: warning})
		}

		p := &Parsed{}
		p.PlateNo = weighing.CleanCode(c["plat kendaraan"])
		if p.PlateNo == "" {
			add("plate_no", "Plat Kendaraan", "Plat Kendaraan wajib diisi", false)
		}
		if isReceipt {
			p.DoorNo = weighing.CleanCode(c["no. pintu"])
		}

		// Date and times: the sheet has a date column and two time-of-day columns.
		date, errDate := parseDate(c["tanggal"])
		if errDate != nil {
			add("tx_date", "Tanggal", errDate.Error(), false)
		}
		clockIn, errIn := parseClock(c["masuk"])
		if errIn != nil {
			add("time_in", "Masuk", errIn.Error(), false)
		}
		clockOut, errOut := parseClock(c["keluar"])
		if errOut != nil {
			add("time_out", "Keluar", errOut.Error(), false)
		}
		wIn, errWIn := parseWeight(c["berat masuk"])
		if errWIn != nil {
			add("weight_in_kg", "Berat Masuk", errWIn.Error(), false)
		}
		wOut, errWOut := parseWeight(c["berat keluar"])
		if errWOut != nil {
			add("weight_out_kg", "Berat Keluar", errWOut.Error(), false)
		}

		if errDate == nil && errIn == nil && errOut == nil && errWIn == nil && errWOut == nil {
			staysTooLong := false
			p.TimeIn = date.Add(clockIn)
			p.TimeOut = date.Add(clockOut)
			if p.TimeOut.Before(p.TimeIn) { // the sheet gives no exit date: a truck leaving after midnight
				p.TimeOut = p.TimeOut.Add(24 * time.Hour)
				// A real crossing is short; 09:00 in and 07:00 out would be a 22-hour stay, which is a typo.
				if p.TimeOut.Sub(p.TimeIn) > maxMidnightStay {
					add("time_out", "Keluar", fmt.Sprintf("Jam keluar (%s) lebih awal dari jam masuk (%s) dan bukan lewat tengah malam: durasinya jadi %d jam. Periksa kedua jam.",
						p.TimeOut.Format("15:04"), p.TimeIn.Format("15:04"), int(p.TimeOut.Sub(p.TimeIn).Hours())), false)
					staysTooLong = true
				}
			}
			p.WeightInKg, p.WeightOutKg = wIn, wOut
			kindRule := weighing.Output
			if isReceipt {
				kindRule = weighing.Receipt
			}
			d, err := weighing.Derive(kindRule, p.TimeIn, p.TimeOut, wIn, wOut, opt.Now)
			if staysTooLong {
				// already reported above
			} else if err != nil {
				pr, _ := weighing.AsProblem(err)
				col := map[string]string{"time_in": "Masuk", "time_out": "Keluar", "weight_in_kg": "Berat Masuk", "weight_out_kg": "Berat Keluar"}[pr.Field]
				add(pr.Field, col, pr.Message, false)
			} else {
				p.TxDate, p.Shift, p.DurationMin, p.NetKg = d.Date, d.Shift, d.DurationMin, d.NetKg
				// The file's own Netto and Shift are formulas; the server recomputes them. A mismatch is a warning.
				if raw := c["netto"]; raw != "" {
					if n, err := parseWeight(raw); err == nil && n != d.NetKg {
						add("net_kg", "Netto", fmt.Sprintf("Netto di file (%d kg) berbeda dari hasil hitung (%d kg); memakai hasil hitung", n, d.NetKg), true)
					}
				}
				if raw := c["shift"]; raw != "" {
					if s, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(strings.ToLower(raw), "shift"))); err == nil && s != d.Shift {
						add("shift", "Shift", fmt.Sprintf("Shift di file (%d) berbeda dari jam masuk (shift %d); memakai shift dari jam masuk", s, d.Shift), true)
					}
				}
			}
		}

		if id := category.resolve(c["jenis_produk"], &probs); id != nil {
			p.CategoryID = *id
		}
		p.LocationID = location.resolve(c["lokasi tujuan"], &probs)

		if isReceipt {
			p.VehicleTypeID = vehicle.resolve(c["jenis kendaraan"], &probs)
			p.RegionID = region.resolve(c["wilayah kota"], &probs)
			p.OriginID = origin.resolve(c["kecamatan"], &probs)
			if p.OriginID != nil {
				o := originByID[*p.OriginID]
				if o.Kind == "blacklist" {
					probs = append(probs, Problem{Field: "origin", Column: "Kecamatan", Code: "blacklist", Message: "Asal BLACKLIST tidak diimpor"})
				}
				if o.RegionID != nil {
					if p.RegionID != nil && *p.RegionID != *o.RegionID {
						add("origin", "Kecamatan", fmt.Sprintf("Kecamatan %q bukan bagian dari wilayah yang tertulis", cleanText(c["kecamatan"])), false)
					}
					if p.RegionID == nil {
						rid := *o.RegionID
						p.RegionID = &rid
					}
				}
			}
		} else {
			p.DriverID = driver.resolve(c["pengemudi"], &probs)
			p.LineID = line.resolve(c["line"], &probs)
			p.ReceiptNo = cleanText(c["no struk"])
			p.ShipperName = cleanText(c["nama ekspenditur"])
			if utf8.RuneCountInString(p.ReceiptNo) > 50 {
				add("receipt_no", "No Struk", "No Struk maksimal 50 karakter", false)
			}
			if utf8.RuneCountInString(p.ShipperName) > 100 {
				add("shipper_name", "Nama Ekspenditur", "Nama Ekspenditur maksimal 100 karakter", false)
			}
		}

		note, err := weighing.CleanNote(c["keterangan"])
		if err != nil {
			add("note", "Keterangan", "Keterangan maksimal 255 karakter", false)
		}
		p.Note = note
		p.OperatorIn, p.OperatorOut = cleanText(c["nama petugas in"]), cleanText(c["nama petugas out"])
		if utf8.RuneCountInString(p.OperatorIn) > maxOperatorLength || utf8.RuneCountInString(p.OperatorOut) > maxOperatorLength {
			add("operator", "Nama Petugas", "Nama petugas maksimal 100 karakter", false)
		}

		res.Problems = probs
		hard := false
		for _, pr := range probs {
			hard = hard || !pr.Warning
		}
		switch {
		case hard:
			res.Status = StatusProblem
		default:
			key := DupKey(p.TimeIn, p.PlateNo, p.WeightInKg, p.WeightOutKg)
			if opt.Existing[key] || seen[key] {
				res.Status = StatusDuplicate
				res.Problems = append(res.Problems, Problem{Field: "duplicate", Message: "sudah ada transaksi yang sama (jam masuk, plat, dan berat); dilewati", Warning: true})
			} else {
				res.Status = StatusOK
				res.Parsed = p
			}
			seen[key] = true
		}
		results = append(results, res)
	}

	list := make([]Unknown, 0, len(unknown))
	for _, u := range unknown {
		list = append(list, *u)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Field != list[j].Field {
			return list[i].Field < list[j].Field
		}
		return list[i].Count > list[j].Count
	})
	return results, list
}

// DateRange returns the earliest and latest transaction date among rows that parsed, used to load
// only the possibly-duplicate part of the database.
func DateRange(rows []RawRow) (from, to time.Time, ok bool) {
	for _, r := range rows {
		d, err := parseDate(r.Cells["tanggal"])
		if err != nil {
			continue
		}
		if !ok || d.Before(from) {
			from = d
		}
		if !ok || d.After(to) {
			to = d
		}
		ok = true
	}
	return
}

// upperFirst starts a message with a capital; the shared validation messages are written in lower case.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
