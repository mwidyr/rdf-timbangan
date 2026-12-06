import { describe, expect, it } from 'vitest'
import { ageInDays, editDecision } from './editWindow.js'

describe('editDecision', () => {
  // The same matrix as backend/internal/editrules (E-01..E-05, E-13).
  it.each([
    ['weighing_admin', '2026-11-10', '2026-11-10', 'allowed'],
    ['weighing_admin', '2026-11-10', '2026-11-11', 'needs_request'],
    ['weighing_admin', '2026-11-10', '2026-11-15', 'needs_request'],
    ['weighing_admin', '2026-11-10', '2026-11-16', 'beyond_limit'],
    ['plant_head', '2026-11-10', '2026-11-10', 'allowed'],
    ['plant_head', '2026-11-10', '2026-11-11', 'allowed'],
    ['plant_head', '2026-11-10', '2026-11-12', 'needs_request'],
    ['plant_head', '2026-11-10', '2026-11-16', 'needs_request'],
    ['plant_manager', '2026-11-10', '2026-12-30', 'allowed'],
    ['viewer', '2026-11-10', '2026-11-10', 'forbidden'],
    ['intruder', '2026-11-10', '2026-11-10', 'forbidden'],
  ])('%s, transaction %s, today %s: %s', (role, tx, today, want) => {
    expect(editDecision(role, tx, today)).toBe(want)
  })

  it('counts calendar days across month ends', () => {
    expect(ageInDays('2026-10-31', '2026-11-01')).toBe(1)
    expect(ageInDays('2026-11-12', '2026-11-12')).toBe(0)
  })
})
