package timeutil

import (
	"testing"
	"time"
)

func at(h, m int) time.Time { return time.Date(2026, 11, 12, h, m, 0, 0, Location) }

// Test IDs D-01..D-06 in docs/09-test-plan-e2e.md.
func TestShiftAtBoundaries(t *testing.T) {
	cases := []struct {
		name string
		t    time.Time
		want int
	}{
		{"07:59 is shift 3", at(7, 59), Shift3},
		{"08:00 is shift 1", at(8, 0), Shift1},
		{"15:59 is shift 1", at(15, 59), Shift1},
		{"16:00 is shift 2", at(16, 0), Shift2},
		{"23:59 is shift 2", at(23, 59), Shift2},
		{"00:00 is shift 3", at(0, 0), Shift3},
	}
	for _, c := range cases {
		if got := ShiftAt(c.t); got != c.want {
			t.Errorf("%s: got shift %d, want %d", c.name, got, c.want)
		}
	}
}

// D-08: the server may run in UTC; the shift must still follow Jakarta wall-clock time.
func TestShiftAtIgnoresInputZone(t *testing.T) {
	utc := time.Date(2026, 11, 12, 1, 0, 0, 0, time.UTC) // 08:00 in Jakarta
	if got := ShiftAt(utc); got != Shift1 {
		t.Errorf("01:00 UTC = 08:00 WIB should be shift 1, got %d", got)
	}
	utc = time.Date(2026, 11, 12, 17, 0, 0, 0, time.UTC) // 00:00 next day in Jakarta
	if got := ShiftAt(utc); got != Shift3 {
		t.Errorf("17:00 UTC = 00:00 WIB should be shift 3, got %d", got)
	}
}

// C-12: a truck weighed in at 23:50 and out at 00:20 belongs to the entry date and shift 2.
func TestDateOfAcrossMidnight(t *testing.T) {
	in := at(23, 50)
	if d := DateOf(in); d.Day() != 12 {
		t.Errorf("date of 23:50 should be the 12th, got %v", d)
	}
	utc := time.Date(2026, 11, 12, 17, 30, 0, 0, time.UTC) // 00:30 on the 13th in Jakarta
	if d := DateOf(utc); d.Day() != 13 {
		t.Errorf("date of 17:30 UTC should be the 13th in Jakarta, got %v", d)
	}
}

func TestDaysBetween(t *testing.T) {
	d := func(day, h int) time.Time { return time.Date(2026, 11, day, h, 0, 0, 0, Location) }
	cases := []struct {
		a, b time.Time
		want int
	}{
		{d(12, 8), d(12, 23), 0},
		{d(12, 23), d(13, 0), 1},
		{d(12, 8), d(14, 8), 2},
		{d(12, 8), d(12, 7), 0},
	}
	for i, c := range cases {
		if got := DaysBetween(c.a, c.b); got != c.want {
			t.Errorf("case %d: got %d want %d", i, got, c.want)
		}
	}
}
