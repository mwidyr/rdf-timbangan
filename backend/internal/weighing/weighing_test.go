package weighing

import (
	"strings"
	"testing"
	"time"

	"timbangan/internal/timeutil"
)

var now = time.Date(2026, 11, 12, 18, 0, 0, 0, timeutil.Location)

func at(h, m int) time.Time { return time.Date(2026, 11, 12, h, m, 0, 0, timeutil.Location) }

func TestCleanCode(t *testing.T) {
	cases := map[string]string{
		"b 9565 por.":      "B 9565 POR", // trailing dot from the client's sample
		"1075 U.":          "1075 U",
		"  b   9204  pja ": "B 9204 PJA",
		"IND-015":          "IND-015",
		"b9047!kiu":        "B9047 KIU",
		"":                 "",
	}
	for in, want := range cases {
		if got := CleanCode(in); got != want {
			t.Errorf("CleanCode(%q) = %q, want %q", in, got, want)
		}
	}
}

// C-01
func TestDeriveReceipt(t *testing.T) {
	d, err := Derive(Receipt, at(14, 20), at(14, 48), 12480, 5230, now)
	if err != nil {
		t.Fatal(err)
	}
	if d.NetKg != 7250 || d.DurationMin != 28 || d.Shift != timeutil.Shift1 || d.Date.Day() != 12 {
		t.Errorf("unexpected derivation: %+v", d)
	}
}

// C-04: a receipt whose empty weight exceeds the loaded weight is a data-entry error.
func TestDeriveReceiptRejectsNegativeNet(t *testing.T) {
	_, err := Derive(Receipt, at(10, 0), at(10, 20), 5000, 9000, now)
	if p, ok := AsProblem(err); !ok || p.Field != "weight_out_kg" {
		t.Errorf("want a problem on weight_out_kg, got %v", err)
	}
}

func TestDeriveOutputUsesAbsoluteDifference(t *testing.T) {
	loadedOut, err1 := Derive(Output, at(9, 0), at(9, 30), 13120, 31000, now) // delivery: empty in, loaded out
	loadedIn, err2 := Derive(Output, at(9, 0), at(9, 30), 31000, 13120, now)  // movement: loaded in, empty out
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	if loadedOut.NetKg != 17880 || loadedIn.NetKg != 17880 {
		t.Errorf("both directions must give 17880 kg, got %d and %d", loadedOut.NetKg, loadedIn.NetKg)
	}
}

// C-05, C-12 and input sanity.
func TestDeriveValidation(t *testing.T) {
	cases := []struct {
		name  string
		in    time.Time
		out   time.Time
		wIn   int
		wOut  int
		field string
	}{
		{"exit before entry", at(10, 30), at(10, 0), 9000, 3000, "time_out"},
		{"entry in the future", at(18, 30), at(19, 0), 9000, 3000, "time_in"},
		{"negative weight in", at(10, 0), at(10, 30), -1, 0, "weight_in_kg"},
		{"zero weight in", at(10, 0), at(10, 30), 0, 0, "weight_in_kg"},
		{"zero weight out", at(10, 0), at(10, 30), 9000, 0, "weight_out_kg"},
		{"absurd weight (typo)", at(10, 0), at(10, 30), 1248000, 0, "weight_in_kg"},
		{"absurd weight out", at(10, 0), at(10, 30), 9000, 250000, "weight_out_kg"},
		{"missing entry time", time.Time{}, at(10, 30), 9000, 3000, "time_in"},
		{"missing exit time", at(10, 0), time.Time{}, 9000, 3000, "time_out"},
	}
	for _, c := range cases {
		_, err := Derive(Receipt, c.in, c.out, c.wIn, c.wOut, now)
		if p, ok := AsProblem(err); !ok || p.Field != c.field {
			t.Errorf("%s: want a problem on %s, got %v", c.name, c.field, err)
		}
	}
	if _, err := Derive(Receipt, at(18, 3), at(18, 4), 9000, 3000, now); err != nil {
		t.Errorf("a few minutes of clock skew must be tolerated: %v", err)
	}
}

// C-12: in 23:50, out 00:20 next day -> date and shift come from the entry time.
func TestDeriveAcrossMidnight(t *testing.T) {
	in := time.Date(2026, 11, 11, 23, 50, 0, 0, timeutil.Location)
	out := time.Date(2026, 11, 12, 0, 20, 0, 0, timeutil.Location)
	d, err := Derive(Receipt, in, out, 10000, 4000, now)
	if err != nil {
		t.Fatal(err)
	}
	if d.Date.Day() != 11 || d.Shift != timeutil.Shift2 || d.DurationMin != 30 {
		t.Errorf("must belong to the 11th, shift 2, 30 minutes: %+v", d)
	}
}

// C-07
func TestCleanNoteLimit(t *testing.T) {
	if _, err := CleanNote(strings.Repeat("a", 255)); err != nil {
		t.Errorf("255 characters must be accepted: %v", err)
	}
	if _, err := CleanNote(strings.Repeat("a", 256)); err == nil {
		t.Error("256 characters must be rejected")
	}
	if _, err := CleanNote(strings.Repeat("é", 255)); err != nil {
		t.Errorf("the limit counts characters, not bytes: %v", err)
	}
	if s, _ := CleanNote("  halo  "); s != "halo" {
		t.Errorf("note must be trimmed, got %q", s)
	}
}
