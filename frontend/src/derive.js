// Preview of the values the server derives (net weight, duration, shift, date). This is a display
// aid only: the server computes the real values and ignores anything sent by the browser. The rules
// mirror backend/internal/weighing and backend/internal/timeutil.
export const MAX_WEIGHT_KG = 200000

// Shift from the wall-clock hour of "YYYY-MM-DDTHH:mm": 08-16 shift 1, 16-24 shift 2, 00-08 shift 3.
export function shiftOf(local) {
  const h = Number(local.slice(11, 13))
  if (h >= 8 && h < 16) return 1
  if (h >= 16) return 2
  return 3
}

const minutes = (local) => {
  const [d, t] = local.split('T')
  const [y, mo, da] = d.split('-').map(Number)
  const [h, mi] = t.split(':').map(Number)
  return Date.UTC(y, mo - 1, da, h, mi) / 60000
}

// kind: 'receipt' (net = in - out) or 'output' (net = |in - out|). Returns {} fields that can be
// computed, plus `error` (a message) when the combination is invalid.
export function previewDerived(kind, timeIn, timeOut, weightIn, weightOut) {
  const out = {}
  if (timeIn) {
    out.shift = shiftOf(timeIn)
    out.date = timeIn.slice(0, 10)
  }
  if (timeIn && timeOut) {
    const d = minutes(timeOut) - minutes(timeIn)
    if (d < 0) out.error = 'Jam keluar tidak boleh sebelum jam masuk.'
    else out.durationMin = d
  }
  const wi = weightIn === '' || weightIn == null ? null : Number(weightIn)
  const wo = weightOut === '' || weightOut == null ? null : Number(weightOut)
  const badWeight = (w) => w != null && Number.isFinite(w) && (w <= 0 || w > MAX_WEIGHT_KG)
  if (badWeight(wi) || badWeight(wo)) out.error = out.error || 'Berat harus lebih dari 0 dan paling besar 200.000 kg.'
  else if (wi != null && wo != null && Number.isFinite(wi) && Number.isFinite(wo)) {
    if (kind === 'receipt' && wo > wi) out.error = out.error || 'Berat keluar tidak boleh lebih besar dari berat masuk pada penerimaan.'
    else out.netKg = kind === 'receipt' ? wi - wo : Math.abs(wi - wo)
  }
  return out
}
