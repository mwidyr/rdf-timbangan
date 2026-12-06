import { render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { describe, expect, it, vi } from 'vitest'

// Every page loads data on open; answer each endpoint with an empty result of the right shape.
const emptyFor = vi.hoisted(() => (url) =>
  url.includes('/dashboard')
    ? (() => {
        const z = { net_kg: 0, trips: 0 }
        const f = { fresh_waste: z, waste_in: z, rdf_msw: z, rdf_lfw: z, delivered: z, receipts: z, outputs: z }
        return {
          period: { date_from: '2026-11-12', date_to: '2026-11-12', granularity: 'day' },
          totals: f, stock: [], stock_total_kg: 0, targets: { waste_in_kg: null, rdf_produced_kg: null, rdf_delivered_kg: null, operating_days: null, daily_rdf_msw_kg: null, daily_rdf_lfw_kg: null, daily_trips: null, daily_vehicles: null, efficiency_pct: 90 }, shifts: [1, 2, 3].map((shift) => ({ shift, ...f })), efficiency_pct: null, operating_days: 0,
          trends: { receipts: [], production: [], deliveries: [] }, by_region: [], production_by_category: [], deliveries_by_offtaker: [], latest: [],
        }
      })()
    : url.includes('/master/') || url.includes('/users') || url.includes('/openings') ? [] : { items: [], total: 0, page: 1, page_size: 50, summary: { count: 0, net_kg: 0 } })

vi.mock('./api.js', () => ({
  api: {
    get: vi.fn((url) => Promise.resolve({ data: emptyFor(url) })),
    post: vi.fn(() => Promise.resolve({ data: {} })),
    patch: vi.fn(() => Promise.resolve({ data: {} })),
  },
  errorMessage: () => 'error',
  errorField: () => undefined,
}))

import App from './App.jsx'
import { AuthContext } from './auth.jsx'
import { allowedPaths, SETTINGS, TABS, visibleSettings, visibleTabs } from './nav.js'

const ROLES = ['plant_manager', 'plant_head', 'weighing_admin', 'viewer']
const userFor = (role) => ({ id: 1, username: role, full_name: `User ${role}`, role, is_active: true })

function renderAt(path, role) {
  const value = { user: role ? userFor(role) : null, loading: false, login: vi.fn(), logout: vi.fn() }
  return render(
    <AuthContext.Provider value={value}>
      <MemoryRouter initialEntries={[path]}>
        <App />
      </MemoryRouter>
    </AuthContext.Provider>,
  )
}

describe('routing and guards', () => {
  it('sends a visitor without a session to the login page', () => {
    renderAt('/penerimaan', null)
    expect(screen.getByRole('button', { name: 'Masuk' })).toBeInTheDocument()
  })

  // A-04: every tab a role may use opens without error and shows its own page.
  it.each(ROLES)('%s can open every tab it is allowed to see', (role) => {
    for (const item of [...visibleTabs(role), ...visibleSettings(role)]) {
      const { unmount } = renderAt(item.path, role)
      expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument()
      expect(screen.getByRole('navigation', { name: 'Menu utama' })).toBeInTheDocument()
      unmount()
    }
  })

  it.each(ROLES)('%s sidebar lists exactly the allowed tabs plus Pengaturan', (role) => {
    renderAt('/', role)
    const nav = screen.getByRole('navigation', { name: 'Menu utama' })
    const links = within(nav).getAllByRole('link').map((a) => a.textContent)
    expect(links.filter((l) => l !== 'Pengaturan')).toEqual(visibleTabs(role).map((t) => t.label))
    expect(links).toContain('Pengaturan')
  })

  // A-05: opening a forbidden URL directly never shows that page.
  it.each(ROLES)('%s is redirected away from every tab it may not use', (role) => {
    const allowed = new Set(allowedPaths(role))
    for (const item of [...TABS, ...SETTINGS].filter((i) => !allowed.has(i.path))) {
      const { unmount } = renderAt(item.path, role)
      expect(screen.queryByRole('heading', { level: 1, name: item.label })).not.toBeInTheDocument()
      unmount()
    }
  })

  it('a Pelihat opening /penerimaan lands on Beranda', () => {
    renderAt('/penerimaan', 'viewer')
    expect(screen.getByRole('heading', { level: 1, name: 'Beranda' })).toBeInTheDocument()
  })

  it('opens the users page for a Plant Manager and refuses it for a Kepala Pelaksana', () => {
    const { unmount } = renderAt('/pengaturan/pengguna', 'plant_manager')
    expect(screen.getByRole('heading', { level: 1, name: 'Pengguna' })).toBeInTheDocument()
    unmount()
    renderAt('/pengaturan/pengguna', 'plant_head')
    expect(screen.queryByRole('heading', { level: 1, name: 'Pengguna' })).not.toBeInTheDocument()
  })

  it('videotron routes need no login', () => {
    renderAt('/tv/lama', null)
    expect(screen.getByRole('heading', { level: 1, name: /Hanggar Sampah Lama/ })).toBeInTheDocument()
  })

  it('/pengaturan opens the profile page, which every role has', () => {
    renderAt('/pengaturan', 'viewer')
    expect(screen.getByRole('heading', { level: 1, name: 'Profil Saya' })).toBeInTheDocument()
  })
})
