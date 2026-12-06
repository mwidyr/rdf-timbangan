package editrules

import (
	"testing"
	"time"

	"timbangan/internal/auth"
	"timbangan/internal/timeutil"
)

func day(d int) time.Time { return time.Date(2026, 11, d, 12, 0, 0, 0, timeutil.Location) }

// E-01..E-05, E-13: every role against the day the edit is made, relative to the transaction date (H).
func TestCheckMatrix(t *testing.T) {
	txDate := timeutil.DateOf(day(10)) // H = the 10th
	cases := []struct {
		role  string
		today int // the day of the edit
		want  Decision
	}{
		{auth.RoleWeighingAdmin, 10, Allowed},      // E-01: Anggota on H
		{auth.RoleWeighingAdmin, 11, NeedsRequest}, // E-02: Anggota on H+1
		{auth.RoleWeighingAdmin, 15, NeedsRequest}, // H+5: last day Anggota can still file a request
		{auth.RoleWeighingAdmin, 16, BeyondLimit},  // H+6: Anggota can no longer edit or request
		{auth.RoleWeighingAdmin, 30, BeyondLimit},
		{auth.RolePlantHead, 10, Allowed},      // E-03: SPV on H
		{auth.RolePlantHead, 11, Allowed},      // E-03: SPV on H+1
		{auth.RolePlantHead, 12, NeedsRequest}, // E-04: SPV on H+2
		{auth.RolePlantHead, 16, NeedsRequest}, // SPV is not capped at H+5 (Q16 still asks the client)
		{auth.RolePlantHead, 30, NeedsRequest},
		{auth.RolePlantManager, 10, Allowed}, // E-05: Pengawas any time
		{auth.RolePlantManager, 12, Allowed},
		{auth.RolePlantManager, 30, Allowed},
		{auth.RoleViewer, 10, Forbidden}, // E-13
		{auth.RoleViewer, 11, Forbidden},
		{"intruder", 10, Forbidden},
	}
	for _, c := range cases {
		if got := Check(c.role, txDate, day(c.today)); got != c.want {
			t.Errorf("%s editing on the %dth (H = 10th): got %v, want %v", c.role, c.today, got, c.want)
		}
	}
}

// The window is about calendar days in Jakarta, not 24-hour periods.
func TestCheckUsesCalendarDays(t *testing.T) {
	txDate := timeutil.DateOf(time.Date(2026, 11, 10, 23, 55, 0, 0, timeutil.Location))
	justAfterMidnight := time.Date(2026, 11, 11, 0, 5, 0, 0, timeutil.Location) // 10 minutes later, but already H+1
	if got := Check(auth.RoleWeighingAdmin, txDate, justAfterMidnight); got != NeedsRequest {
		t.Errorf("Anggota just after midnight is on H+1 and needs a request, got %v", got)
	}
	if got := Check(auth.RolePlantHead, txDate, justAfterMidnight); got != Allowed {
		t.Errorf("SPV just after midnight is still within H+1, got %v", got)
	}
}

func TestCanCreate(t *testing.T) {
	txDate := timeutil.DateOf(day(10))
	cases := []struct {
		role  string
		today int
		want  Decision
	}{
		{auth.RoleWeighingAdmin, 10, Allowed},
		{auth.RoleWeighingAdmin, 11, Allowed}, // yesterday's late-night truck keyed in the next morning
		{auth.RoleWeighingAdmin, 12, TooOldToCreate},
		{auth.RolePlantHead, 30, Allowed},
		{auth.RolePlantManager, 30, Allowed},
		{auth.RoleViewer, 10, Forbidden},
	}
	for _, c := range cases {
		if got := CanCreate(c.role, txDate, day(c.today)); got != c.want {
			t.Errorf("%s creating on the %dth for the 10th: got %v, want %v", c.role, c.today, got, c.want)
		}
	}
}
