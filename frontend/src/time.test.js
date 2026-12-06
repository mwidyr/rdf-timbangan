import { describe, expect, it } from 'vitest'
import { formatDate, formatDateTime, fromApiTime, nowLocalJakarta, todayJakarta, toApiTime } from './time.js'

describe('time helpers', () => {
  it('sends datetime-local values with the Jakarta offset', () => {
    expect(toApiTime('2026-11-12T14:20')).toBe('2026-11-12T14:20:00+07:00')
    expect(toApiTime('')).toBe('')
  })

  it('shows API times in Jakarta whatever the browser zone is', () => {
    expect(fromApiTime('2026-11-12T14:20:00+07:00')).toBe('2026-11-12T14:20')
    expect(fromApiTime('2026-11-12T07:20:00Z')).toBe('2026-11-12T14:20') // UTC input -> WIB
    expect(fromApiTime('2026-11-12T17:30:00Z')).toBe('2026-11-13T00:30') // crosses midnight in Jakarta
    expect(fromApiTime('')).toBe('')
  })

  it('round-trips a form value', () => {
    expect(fromApiTime(toApiTime('2026-11-12T23:50'))).toBe('2026-11-12T23:50')
  })

  it('formats for display', () => {
    expect(formatDate('2026-11-12')).toBe('12/11/2026')
    expect(formatDateTime('2026-11-12T07:20:00Z')).toBe('12/11/2026 14:20')
  })

  it("knows today's date in Jakarta, not in UTC", () => {
    const lateUtc = new Date('2026-11-12T20:00:00Z') // already the 13th in Jakarta
    expect(todayJakarta(lateUtc)).toBe('2026-11-13')
    expect(nowLocalJakarta(lateUtc)).toBe('2026-11-13T03:00')
  })
})
