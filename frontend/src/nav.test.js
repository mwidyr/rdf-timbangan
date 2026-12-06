import { describe, expect, it } from 'vitest'
import { SETTINGS, TABS, allowedPaths, visibleSettings, visibleTabs } from './nav.js'

const labels = (items) => items.map((i) => i.label)

// A-04 / A-05 (docs/09-test-plan-e2e.md): each role gets exactly the tabs it is allowed to use.
describe('navigation per role', () => {
  it('Plant Manager sees every tab and every settings page', () => {
    expect(visibleTabs('plant_manager')).toHaveLength(TABS.length)
    expect(visibleSettings('plant_manager')).toHaveLength(SETTINGS.length)
  })

  it('Kepala Pelaksana sees reports and approvals but not user management or videotron settings', () => {
    expect(labels(visibleTabs('plant_head'))).toContain('Laporan')
    const settings = labels(visibleSettings('plant_head'))
    expect(settings).toEqual(expect.arrayContaining(['Master Data', 'Target', 'Impor Excel', 'Audit Log', 'Profil Saya']))
    expect(settings).not.toContain('Pengguna')
    expect(settings).not.toContain('Layar Videotron')
  })

  it('Admin Timbangan can input and see approvals, but has no reports, audit or master data', () => {
    expect(labels(visibleTabs('weighing_admin'))).toEqual([
      'Beranda', 'Monitoring', 'Penerimaan Sampah', 'Produksi', 'Pengiriman', 'Timbangan', 'Stok', 'Menunggu Persetujuan',
    ])
    expect(labels(visibleSettings('weighing_admin'))).toEqual(['Profil Saya'])
  })

  it('Pelihat sees only dashboards and the stock summary, plus their own profile', () => {
    expect(labels(visibleTabs('viewer'))).toEqual(['Beranda', 'Monitoring', 'Stok'])
    expect(labels(visibleSettings('viewer'))).toEqual(['Profil Saya'])
  })

  it('an unknown role gets nothing', () => {
    expect(allowedPaths('intruder')).toEqual([])
  })

  it('every tab names the milestone that will build it', () => {
    for (const item of [...TABS, ...SETTINGS]) expect(item.milestone).toMatch(/^M\d+$/)
  })

  it('paths are unique', () => {
    const paths = [...TABS, ...SETTINGS].map((i) => i.path)
    expect(new Set(paths).size).toBe(paths.length)
  })
})
