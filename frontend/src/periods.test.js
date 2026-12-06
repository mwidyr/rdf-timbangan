import { describe, expect, it } from 'vitest'
import { periodRange } from './periods.js'

describe('periodRange', () => {
  // 12 Nov 2026 is a Thursday.
  it('day is just today', () => expect(periodRange('day', '2026-11-12')).toEqual(['2026-11-12', '2026-11-12']))
  it('week starts on Monday', () => expect(periodRange('week', '2026-11-12')).toEqual(['2026-11-09', '2026-11-12']))
  it('week of a Monday and of a Sunday', () => {
    expect(periodRange('week', '2026-11-09')).toEqual(['2026-11-09', '2026-11-09'])
    expect(periodRange('week', '2026-11-15')).toEqual(['2026-11-09', '2026-11-15'])
  })
  it('week crosses a month boundary', () => expect(periodRange('week', '2026-12-02')).toEqual(['2026-11-30', '2026-12-02']))
  it('month and year start on the first', () => {
    expect(periodRange('month', '2026-11-12')).toEqual(['2026-11-01', '2026-11-12'])
    expect(periodRange('year', '2026-11-12')).toEqual(['2026-01-01', '2026-11-12'])
  })
})
