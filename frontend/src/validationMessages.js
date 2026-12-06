// The browser's own validation tooltips ("Please fill out this field") follow the browser language,
// not the page. Every form that still relies on required, min, max or minlength gets its message
// replaced here, once, instead of re-implementing each check in each form.
function messageFor(el) {
  const v = el.validity
  const isDate = el.type === 'date' || el.type === 'datetime-local'
  if (v.valueMissing) {
    if (el.tagName === 'SELECT') return 'Pilih salah satu pilihan'
    if (el.type === 'file') return 'Pilih berkas terlebih dahulu'
    if (el.type === 'checkbox') return 'Centang kotak ini untuk melanjutkan'
    return 'Kolom ini wajib diisi'
  }
  if (v.tooShort) return `Minimal ${el.minLength} karakter`
  if (v.rangeUnderflow) return isDate ? `Tanggal tidak boleh sebelum ${el.min}` : `Nilai minimal ${el.min}`
  if (v.rangeOverflow) return isDate ? `Tanggal tidak boleh setelah ${el.max}` : `Nilai maksimal ${el.max}`
  if (v.stepMismatch) return 'Nilai tidak sesuai kelipatan yang diizinkan'
  if (v.typeMismatch || v.badInput) return 'Isi dengan format yang benar'
  if (v.patternMismatch) return 'Format isian tidak sesuai'
  return ''
}

export function installIndonesianValidation(doc = document) {
  // `invalid` does not bubble, so it is caught in the capture phase.
  doc.addEventListener(
    'invalid',
    (e) => {
      const el = e.target
      if (typeof el.setCustomValidity !== 'function') return
      el.setCustomValidity('') // read the real state, not the message set last time
      const msg = messageFor(el)
      if (msg) el.setCustomValidity(msg)
    },
    true,
  )
  // A custom message keeps the field invalid until it is cleared, so clear it as soon as the user edits.
  const clear = (e) => {
    if (typeof e.target.setCustomValidity === 'function') e.target.setCustomValidity('')
  }
  doc.addEventListener('input', clear, true)
  doc.addEventListener('change', clear, true)
}
