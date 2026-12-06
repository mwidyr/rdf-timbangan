package importer

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"timbangan/internal/timeutil"
)

// Cell values arrive as read from the sheet with raw values: dates and times as Excel serial numbers
// ("46338", "0.597222"), text as typed. These parsers accept both forms because the client's files
// mix them (docs/06-excel-import.md).

var dateLayouts = []string{
	"2006-01-02", "02/01/2006", "2/1/2006", "02-01-2006", "2-1-2006",
	"2 Jan 2006", "02 Jan 2006", "2-Jan-2006", "02-Jan-2006", "2 January 2006", "02 January 2006",
}

// parseDate returns the calendar date at midnight in the plant's time zone.
func parseDate(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, fmt.Errorf("tanggal wajib diisi")
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil {
		if f < 1 || f > 2958465 { // 1900-01-01 .. 9999-12-31
			return time.Time{}, fmt.Errorf("tanggal tidak valid: %s", raw)
		}
		t, err := excelize.ExcelDateToTime(f, false)
		if err != nil {
			return time.Time{}, fmt.Errorf("tanggal tidak valid: %s", raw)
		}
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, timeutil.Location), nil
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, timeutil.Location), nil
		}
	}
	return time.Time{}, fmt.Errorf("format tanggal tidak dikenal: %q", raw)
}

// minDateTimeSerial is the Excel serial of 1982-01-01, far earlier than any weighing date.
const minDateTimeSerial = 30000

var clockPattern = regexp.MustCompile(`^(\d{1,2})[:.](\d{2})(?:[:.](\d{2}))?$`)

// parseClock returns the time of day as a duration since midnight. A serial with an integer part
// (a full date-time) contributes only its fraction.
func parseClock(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("jam wajib diisi")
	}
	if f, err := strconv.ParseFloat(raw, 64); err == nil && (f < 1 || f >= minDateTimeSerial) {
		// A serial below 1 is a pure time of day; one past minDateTimeSerial (1982) is a full
		// date-time. Anything in between cannot be either, so "14.20" falls through to HH.MM below.
		if f < 0 {
			return 0, fmt.Errorf("jam tidak valid: %s", raw)
		}
		frac := f - math.Floor(f)
		// Round to the nearest second to absorb floating point noise (0.597222... = 14:20:00).
		secs := int(math.Round(frac * 86400))
		if secs >= 86400 {
			secs = 0
		}
		return time.Duration(secs) * time.Second, nil
	}
	if m := clockPattern.FindStringSubmatch(raw); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		s := 0
		if m[3] != "" {
			s, _ = strconv.Atoi(m[3])
		}
		if h > 23 || mi > 59 || s > 59 {
			return 0, fmt.Errorf("jam tidak valid: %q", raw)
		}
		return time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(s)*time.Second, nil
	}
	return 0, fmt.Errorf("format jam tidak dikenal: %q", raw)
}

var thousandsPattern = regexp.MustCompile(`^\d{1,3}([.,]\d{3})+$`)

// parseWeight reads a whole number of kilograms. "12.480" and "12,480" are thousand separators;
// anything fractional beyond rounding noise is refused because the weighbridge reports whole kg.
func parseWeight(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, fmt.Errorf("berat wajib diisi")
	}
	if thousandsPattern.MatchString(raw) {
		raw = strings.NewReplacer(".", "", ",", "").Replace(raw)
	}
	raw = strings.ReplaceAll(raw, " ", "")
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, fmt.Errorf("berat harus berupa angka: %q", raw)
	}
	if math.Abs(f-math.Round(f)) > 0.01 {
		return 0, fmt.Errorf("berat harus bilangan bulat kg: %q", raw)
	}
	return int(math.Round(f)), nil
}

// matchKey makes two spellings of the same name comparable: lower case, letters and digits only.
// "TAMANSARI", "Taman Sari" and "TAMAN  SARI." all give "tamansari"; this is what absorbs the
// spelling differences found in the client's own dropdowns.
func matchKey(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// cleanText trims and collapses whitespace.
func cleanText(s string) string { return strings.Join(strings.Fields(s), " ") }
