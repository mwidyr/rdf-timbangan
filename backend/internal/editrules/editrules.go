// Package editrules decides who may change a transaction directly, from the client's approval
// diagram (docs/02-roles-permissions.md). "H" is the transaction date; the limit is measured from
// the transaction date to the day the edit is made.
package editrules

import (
	"time"

	"timbangan/internal/auth"
	"timbangan/internal/timeutil"
)

// Decision is the outcome of an edit check.
type Decision int

const (
	// Allowed: the role may edit or delete right now.
	Allowed Decision = iota
	// NeedsRequest: outside the role's window; an edit request must be approved first (M6).
	NeedsRequest
	// Forbidden: the role may never edit transactions.
	Forbidden
	// TooOldToCreate: Anggota may not enter a NEW row this old. Unlike an edit there is no row to file
	// a request against, so only SPV and Pengawas can enter it.
	TooOldToCreate
	// BeyondLimit: too old for the role to even file a request (Anggota after H+5); only SPV and
	// Pengawas can still act on it.
	BeyondLimit
)

// RequestWindowDays is how many days after the transaction date Anggota may still file an edit
// request (client feedback 25 Nov 2026, open question Q16).
const RequestWindowDays = 5

// Check applies the rule for a transaction dated txDate when the edit happens at `now`.
//
//	Plant Manager (Pengawas)       any time
//	Plant Head (SPV)               up to H+1
//	Weighing Admin (Anggota)       on H only; request from H+1 to H+5; nothing after H+5
//	Viewer (Pelihat)               never
func Check(role string, txDate, now time.Time) Decision {
	age := timeutil.DaysBetween(txDate, now) // 0 on the transaction date, 1 the next day
	switch role {
	case auth.RolePlantManager:
		return Allowed
	case auth.RolePlantHead:
		if age <= 1 {
			return Allowed
		}
		return NeedsRequest
	case auth.RoleWeighingAdmin:
		if age <= 0 {
			return Allowed
		}
		if age <= RequestWindowDays {
			return NeedsRequest
		}
		return BeyondLimit
	default:
		return Forbidden
	}
}

// CanCreate decides whether a role may enter a NEW transaction dated txDate. Entering a new record
// is not an edit, but unlimited back-dating by Anggota would bypass the edit window, so Anggota may
// back-date by one day (a truck weighed in just before midnight is often keyed in after it) and
// anything older is refused. The client has not specified this (open question Q15).
func CanCreate(role string, txDate, now time.Time) Decision {
	age := timeutil.DaysBetween(txDate, now)
	switch role {
	case auth.RolePlantManager, auth.RolePlantHead:
		return Allowed
	case auth.RoleWeighingAdmin:
		if age <= 1 {
			return Allowed
		}
		return TooOldToCreate
	default:
		return Forbidden
	}
}
