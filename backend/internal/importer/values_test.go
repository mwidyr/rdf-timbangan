package importer

import (
	"testing"
	"time"
)

func TestParseDate(t *testing.T) {
	ok := map[string]string{
		"46338":        "2026-11-12", // Excel serial
		"46338.0":      "2026-11-12",
		"2026-11-12":   "2026-11-12",
		"12/11/2026":   "2026-11-12", // day first
		"2/11/2026":    "2026-11-02",
		"12-11-2026":   "2026-11-12",
		"12-Nov-2026":  "2026-11-12",
		"12 Nov 2026":  "2026-11-12",
		" 2026-11-12 ": "2026-11-12",
	}
	for in, want := range ok {
		got, err := parseDate(in)
		if err != nil || got.Format("2006-01-02") != want {
			t.Errorf("parseDate(%q) = %v, %v; want %s", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "besok", "31/02/2026", "0", "-5", "99999999", "12.11.26"} {
		if _, err := parseDate(bad); err == nil {
			t.Errorf("parseDate(%q) should fail", bad)
		}
	}
}

func TestParseClock(t *testing.T) {
	ok := map[string]time.Duration{
		"14:20":              14*time.Hour + 20*time.Minute,
		"14:20:30":           14*time.Hour + 20*time.Minute + 30*time.Second,
		"14.20":              14*time.Hour + 20*time.Minute,
		"7:05":               7*time.Hour + 5*time.Minute,
		"0.5972222222222222": 14*time.Hour + 20*time.Minute, // serial fraction with float noise
		"46338.5972222222":   14*time.Hour + 20*time.Minute, // full date-time serial: only the fraction counts
		"0":                  0,
		"0.9999999999":       0, // rounds up to midnight, not 24:00
	}
	for in, want := range ok {
		got, err := parseClock(in)
		if err != nil || got != want {
			t.Errorf("parseClock(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "25:00", "14:60", "abc", "1420", "-0.5", "2"} {
		if _, err := parseClock(bad); err == nil {
			t.Errorf("parseClock(%q) should fail", bad)
		}
	}
}

func TestParseWeight(t *testing.T) {
	ok := map[string]int{"12480": 12480, "12480.0": 12480, "12.480": 12480, "12,480": 12480, "1.248.000": 1248000, " 5230 ": 5230, "0": 0, "12480.004": 12480}
	for in, want := range ok {
		got, err := parseWeight(in)
		if err != nil || got != want {
			t.Errorf("parseWeight(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "abc", "12480.5", "12,5", "12 kg"} {
		if _, err := parseWeight(bad); err == nil {
			t.Errorf("parseWeight(%q) should fail", bad)
		}
	}
}

// The matching key is what absorbs the spelling differences between the client's dropdowns.
func TestMatchKey(t *testing.T) {
	same := [][]string{
		{"TAMANSARI", "TAMAN SARI", "Taman  Sari.", "taman-sari"},
		{"PALMERAH", "PAL MERAH"},
		{"KRAMAT JATI", "KRAMATJATI"},
		{"TPS 3R  Cakung", "TPS 3R Cakung", "tps 3r cakung"},
	}
	for _, group := range same {
		for _, s := range group[1:] {
			if matchKey(s) != matchKey(group[0]) {
				t.Errorf("%q and %q should match", group[0], s)
			}
		}
	}
	if matchKey("TAMBORA") == matchKey("TAMAN SARI") || matchKey("JAKARTA BARAT") == matchKey("JAKARTA UTARA") {
		t.Error("different names must not match")
	}
	if matchKey("-") != "" || matchKey("  ") != "" {
		t.Error("punctuation-only text has no key")
	}
}
