import { describe, expect, it } from 'vitest'
import { previewDerived, shiftOf } from './derive.js'

// D-01..D-06 in docs/09-test-plan-e2e.md
describe('shiftOf', () => {
  it.each([
    ['2026-11-12T07:59', 3], ['2026-11-12T08:00', 1], ['2026-11-12T15:59', 1],
    ['2026-11-12T16:00', 2], ['2026-11-12T23:59', 2], ['2026-11-12T00:00', 3],
  ])('%s is shift %i', (t, shift) => expect(shiftOf(t)).toBe(shift))
})

describe('previewDerived', () => {
  it('computes net, duration, shift and date for a receipt', () => {
    expect(previewDerived('receipt', '2026-11-12T14:20', '2026-11-12T14:48', 12480, 5230)).toEqual({
      shift: 1, date: '2026-11-12', durationMin: 28, netKg: 7250,
    })
  })

  it('handles a truck crossing midnight', () => {
    const d = previewDerived('receipt', '2026-11-11T23:50', '2026-11-12T00:20', 10000, 4000)
    expect(d).toMatchObject({ date: '2026-11-11', shift: 2, durationMin: 30 })
  })

  it('uses the absolute difference for outputs', () => {
    expect(previewDerived('output', '2026-11-12T09:00', '2026-11-12T09:30', 13120, 31000).netKg).toBe(17880)
    expect(previewDerived('output', '2026-11-12T09:00', '2026-11-12T09:30', 31000, 13120).netKg).toBe(17880)
  })

  it('flags invalid input the same way the server does', () => {
    expect(previewDerived('receipt', '2026-11-12T10:00', '2026-11-12T09:00', 9000, 3000).error).toMatch(/Jam keluar/)
    expect(previewDerived('receipt', '2026-11-12T10:00', '2026-11-12T10:30', 3000, 9000).error).toMatch(/Berat keluar/)
    expect(previewDerived('receipt', '2026-11-12T10:00', '2026-11-12T10:30', 1248000, 0).error).toMatch(/lebih dari 0/)
    expect(previewDerived('receipt', '2026-11-12T10:00', '2026-11-12T10:30', 9000, 0).error).toMatch(/lebih dari 0/)
    expect(previewDerived('output', '2026-11-12T10:00', '2026-11-12T10:30', 0, 5000).error).toMatch(/lebih dari 0/)
  })

  it('returns only what it can compute from partial input', () => {
    expect(previewDerived('receipt', '2026-11-12T10:00', '', '', '')).toEqual({ shift: 1, date: '2026-11-12' })
    expect(previewDerived('receipt', '', '', 9000, 3000)).toEqual({ netKg: 6000 })
  })
})
