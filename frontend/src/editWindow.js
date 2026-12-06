// UI mirror of backend/internal/editrules: decides whether to show "Ubah/Hapus" or "Ajukan
// permohonan". The API enforces the real rule; this only avoids offering buttons that would fail.
import { PH, PM, VW, WA } from './nav.js'

// Whole calendar days from the transaction date (YYYY-MM-DD) to today (YYYY-MM-DD), both Jakarta dates.
export function ageInDays(txDate, today) {
  const t = (s) => Date.UTC(...s.split('-').map((n, i) => (i === 1 ? Number(n) - 1 : Number(n))))
  return Math.round((t(today) - t(txDate)) / 86400000)
}

// Anggota can still file a request up to H+5 (open question Q16); after that only SPV/Pengawas act.
const REQUEST_WINDOW_DAYS = 5

// 'allowed' | 'needs_request' | 'beyond_limit' | 'forbidden'
export function editDecision(role, txDate, today) {
  const age = ageInDays(txDate, today)
  switch (role) {
    case PM:
      return 'allowed'
    case PH:
      return age <= 1 ? 'allowed' : 'needs_request'
    case WA:
      if (age <= 0) return 'allowed'
      return age <= REQUEST_WINDOW_DAYS ? 'needs_request' : 'beyond_limit'
    case VW:
    default:
      return 'forbidden'
  }
}
