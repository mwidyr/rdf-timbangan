package handlers

import "testing"

func TestCSVSafe(t *testing.T) {
	cases := map[string]string{
		"B 9204 PJA":                    "B 9204 PJA",
		"":                              "",
		`=HYPERLINK("http://x","y")`:    `'=HYPERLINK("http://x","y")`,
		"+1+1":                          "'+1+1",
		"-2":                            "'-2",
		"@SUM(A1)":                      "'@SUM(A1)",
		"\t=1":                          "'\t=1",
		"12/11/2026":                    "12/11/2026",
		"nilai = 3 (tidak diawali '=')": "nilai = 3 (tidak diawali '=')",
	}
	for in, want := range cases {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", in, got, want)
		}
	}
}
