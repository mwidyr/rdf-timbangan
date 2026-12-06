// Package weighing holds the pure rules for one weighbridge transaction: cleaning identifiers and
// deriving net weight, duration, shift and date. No database, no HTTP, so every rule is unit-tested.
package weighing

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"timbangan/internal/timeutil"
)

// Kind says which sheet of the client's template a transaction belongs to; it decides the net rule.
type Kind int

const (
	// Receipt: a loaded truck enters and leaves empty, so net = weight in - weight out.
	Receipt Kind = iota
	// Output (production movement or delivery): the truck may be loaded on the way in or the way
	// out, and the template gives no net formula (open question Q14), so net = |in - out|.
	Output
)

// MaxWeightKg guards against typos such as an extra digit; no vehicle on the weighbridge exceeds it.
const MaxWeightKg = 200_000

// MaxFutureSkew allows for the clock of the entry PC running slightly ahead of the server.
const MaxFutureSkew = 5 * time.Minute

// MaxNoteLength is the client's limit for the free-text note.
const MaxNoteLength = 255

// Problem is a validation failure tied to one input field.
type Problem struct {
	Field   string
	Message string
}

func (p *Problem) Error() string { return p.Message }

func problem(field, msg string) error { return &Problem{Field: field, Message: msg} }

// AsProblem returns the *Problem inside err, if any.
func AsProblem(err error) (*Problem, bool) {
	var p *Problem
	if errors.As(err, &p) {
		return p, true
	}
	return nil, false
}

var codeNoise = regexp.MustCompile(`[^A-Z0-9 \-/]`)

// CleanCode normalises a plate or door number the way the client wants them entered (slide 28 of
// their deck shows "B 9565 POR." and "1075 U." with stray dots): upper case, no punctuation other
// than hyphen and slash, single spaces.
func CleanCode(s string) string {
	s = strings.ToUpper(s)
	s = codeNoise.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

// Derived is everything the server computes; clients never supply these.
type Derived struct {
	Date        time.Time // calendar date of time_in, plant time zone
	Shift       int
	DurationMin int
	NetKg       int
}

// Derive validates the times and weights of a transaction and computes the derived values.
// `now` is injected so tests can pin the clock.
func Derive(kind Kind, timeIn, timeOut time.Time, weightIn, weightOut int, now time.Time) (Derived, error) {
	if timeIn.IsZero() {
		return Derived{}, problem("time_in", "jam masuk wajib diisi")
	}
	if timeOut.IsZero() {
		return Derived{}, problem("time_out", "jam keluar wajib diisi")
	}
	if timeOut.Before(timeIn) {
		return Derived{}, problem("time_out", "jam keluar tidak boleh sebelum jam masuk")
	}
	if timeIn.After(now.Add(MaxFutureSkew)) {
		return Derived{}, problem("time_in", "jam masuk tidak boleh di masa depan")
	}
	if weightIn <= 0 || weightIn > MaxWeightKg {
		return Derived{}, problem("weight_in_kg", "berat masuk harus lebih dari 0 dan paling besar 200.000 kg")
	}
	if weightOut <= 0 || weightOut > MaxWeightKg {
		return Derived{}, problem("weight_out_kg", "berat keluar harus lebih dari 0 dan paling besar 200.000 kg")
	}

	var net int
	switch kind {
	case Receipt:
		if weightOut > weightIn {
			return Derived{}, problem("weight_out_kg", "berat keluar tidak boleh lebih besar dari berat masuk pada penerimaan")
		}
		net = weightIn - weightOut
	default:
		net = weightIn - weightOut
		if net < 0 {
			net = -net
		}
	}

	return Derived{
		Date:        timeutil.DateOf(timeIn),
		Shift:       timeutil.ShiftAt(timeIn),
		DurationMin: int(timeOut.Sub(timeIn).Minutes()),
		NetKg:       net,
	}, nil
}

// CleanNote trims a free-text note and enforces the length limit (counted in characters).
func CleanNote(s string) (string, error) {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > MaxNoteLength {
		return "", problem("note", "keterangan maksimal 255 karakter")
	}
	return s, nil
}
