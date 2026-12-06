// Package timeutil holds the plant's calendar rules in one place: the time zone, the transaction
// date and the shift. Every date/shift calculation in the backend goes through here so the rules
// cannot drift between modules.
package timeutil

import "time"

// Location is the plant's time zone (Asia/Jakarta). It is loaded once; if the tz database is
// missing, a fixed UTC+7 zone is used (Jakarta has no daylight saving), so shifts stay correct.
var Location = loadLocation()

func loadLocation() *time.Location {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return loc
	}
	return time.FixedZone("WIB", 7*60*60)
}

// Shifts. A calendar day is split as: Shift 3 00:00-08:00, Shift 1 08:00-16:00, Shift 2 16:00-24:00.
// All three belong to the same calendar date (client decision): the day total is simply the
// calendar-date total.
const (
	Shift1 = 1
	Shift2 = 2
	Shift3 = 3
)

// ShiftAt returns the shift for a moment in time, decided by the wall clock in the plant's time zone.
func ShiftAt(t time.Time) int {
	h := t.In(Location).Hour()
	switch {
	case h >= 8 && h < 16:
		return Shift1
	case h >= 16:
		return Shift2
	default:
		return Shift3
	}
}

// DateOf returns the calendar date (midnight, plant time zone) a moment belongs to.
func DateOf(t time.Time) time.Time {
	y, m, d := t.In(Location).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Location)
}

// Today returns today's calendar date in the plant's time zone.
func Today() time.Time { return DateOf(time.Now()) }

// DaysBetween returns how many calendar days `later` is after `earlier` (both reduced to their
// plant-time-zone date). It is 0 for the same day and 1 for the next day.
func DaysBetween(earlier, later time.Time) int {
	a, b := DateOf(earlier), DateOf(later)
	// Both are midnight in the same zone, so rounding absorbs any DST quirks (none in Jakarta).
	return int(b.Sub(a).Hours()/24 + 0.5)
}
