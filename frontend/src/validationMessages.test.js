import { beforeAll, beforeEach, describe, expect, it } from 'vitest'
import { installIndonesianValidation } from './validationMessages.js'

beforeAll(() => installIndonesianValidation())
beforeEach(() => {
  document.body.innerHTML = ''
})

function field(html) {
  document.body.innerHTML = `<form>${html}</form>`
  const el = document.querySelector('input,select,textarea')
  el.form.reportValidity()
  return el
}

describe('Indonesian validation messages', () => {
  it('replaces the browser wording for a missing value', () => {
    expect(field('<input required>').validationMessage).toBe('Kolom ini wajib diisi')
    expect(field('<select required><option value="">pilih</option></select>').validationMessage).toBe('Pilih salah satu pilihan')
    expect(field('<input type="file" required>').validationMessage).toBe('Pilih berkas terlebih dahulu')
  })

  it('names the limit that was broken', () => {
    expect(field('<input type="number" min="0" max="10" value="11">').validationMessage).toBe('Nilai maksimal 10')
    expect(field('<input type="number" min="1" value="0">').validationMessage).toBe('Nilai minimal 1')
    expect(field('<input type="date" max="2026-12-05" value="2026-12-06">').validationMessage).toBe('Tanggal tidak boleh setelah 2026-12-05')
  })

  it('clears the message as soon as the user edits, so the field is not stuck invalid', () => {
    const el = field('<input required>')
    expect(el.validationMessage).not.toBe('')
    el.value = 'x'
    el.dispatchEvent(new Event('input', { bubbles: true }))
    expect(el.validationMessage).toBe('')
    expect(el.checkValidity()).toBe(true)
  })
})
