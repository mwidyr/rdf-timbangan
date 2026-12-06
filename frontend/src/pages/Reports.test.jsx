import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('../api.js', () => ({ api, errorMessage: (e) => e?.response?.data?.error || 'error', errorField: () => undefined }))
const dl = vi.hoisted(() => ({ downloadExport: vi.fn() }))
vi.mock('../download.js', () => dl)

import { AuthContext } from '../auth.jsx'
import { todayJakarta } from '../time.js'
import AuditLog from './AuditLog.jsx'
import Laporan from './Laporan.jsx'

const as = (ui, role = 'plant_head') =>
  render(
    <AuthContext.Provider value={{ user: { id: 1, role, full_name: 'X' }, loading: false, logout: vi.fn() }}>
      <MemoryRouter>{ui}</MemoryRouter>
    </AuthContext.Provider>,
  )

const audit = (over = {}) => ({
  id: 9, occurred_at: '2026-11-12T10:15:00+07:00', user_id: 2, username: 'andi', full_name: 'Andi', action: 'update', entity: 'receipts',
  entity_id: '5', old_values: { plate_no: 'B 1 A' }, new_values: { plate_no: 'B 2 B' }, reason: 'izin edit #1', ...over,
})
let auditData
beforeEach(() => {
  vi.clearAllMocks()
  auditData = { items: [audit(), audit({ id: 8, user_id: null, username: null, full_name: null, action: 'update', entity: 'edit_requests', entity_id: '1', old_values: { status: 'disetujui' }, new_values: { status: 'kedaluwarsa' }, reason: 'jendela edit habis' })], total: 2 }
  api.get.mockImplementation((url) => {
    if (url === '/audit-logs/options') return Promise.resolve({ data: { users: [{ id: 2, username: 'andi', full_name: 'Andi' }], entities: ['edit_requests', 'receipts'], actions: ['create', 'update', 'approve', 'reject'] } })
    if (url === '/audit-logs/') return Promise.resolve({ data: auditData })
    return Promise.reject(new Error('unexpected ' + url))
  })
})

const lastAudit = () => api.get.mock.calls.filter(([u]) => u === '/audit-logs/').at(-1)[1].params

describe('Audit Log page', () => {
  it('lists entries newest first with actor, action, entity and reason; system events have no user', async () => {
    as(<AuditLog />)
    const table = await screen.findByRole('table', { name: 'Daftar audit log' })
    expect(within(table).getByText('Andi (andi)')).toBeInTheDocument()
    expect(within(table).getByText('izin edit #1')).toBeInTheDocument()
    expect(within(table).getByText('Permohonan edit')).toBeInTheDocument()
    expect(within(table).getByText('(sistem)')).toBeInTheDocument()
    expect(within(table).getAllByText('12/11/2026 10:15').length).toBe(2)
    expect(screen.getByText('2 catatan')).toBeInTheDocument()
    expect(lastAudit()).toMatchObject({ page: 1, page_size: 50 })
  })

  it('offers the M6 approval trail as filters (entity edit_requests, actions approve and reject)', async () => {
    as(<AuditLog />)
    await screen.findByRole('table', { name: 'Daftar audit log' })
    expect(await screen.findByRole('option', { name: 'Permohonan edit' })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'Setujui' })).toBeInTheDocument()
    expect(screen.getByRole('option', { name: 'Tolak' })).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Entitas'), { target: { value: 'edit_requests' } })
    fireEvent.change(screen.getByLabelText('Aksi'), { target: { value: 'approve' } })
    fireEvent.change(screen.getByLabelText('Pengguna'), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText('Cari ID'), { target: { value: '12' } })
    fireEvent.change(screen.getByLabelText('Dari tanggal'), { target: { value: '2026-11-01' } })
    await waitFor(() => expect(lastAudit()).toMatchObject({ entity: 'edit_requests', action: 'approve', user_id: '2', q: '12', date_from: '2026-11-01', page: 1 }))
    fireEvent.click(screen.getByRole('button', { name: 'Atur ulang' }))
    await waitFor(() => expect(lastAudit()).toEqual({ page: 1, page_size: 50 }))
  })

  it('shows the old and new values of an entry on demand', async () => {
    as(<AuditLog />)
    const table = await screen.findByRole('table', { name: 'Daftar audit log' })
    expect(screen.queryByRole('table', { name: 'Selisih nilai' })).toBeNull()
    fireEvent.click(within(table).getAllByRole('button', { name: 'Detail' })[0])
    const diff = await screen.findByRole('table', { name: 'Selisih nilai' })
    expect(within(diff).getByText('plate_no')).toBeInTheDocument()
    expect(within(diff).getByText('B 1 A')).toBeInTheDocument()
    expect(within(diff).getByText('B 2 B')).toBeInTheDocument()
    fireEvent.click(within(table).getByRole('button', { name: 'Tutup' }))
    expect(screen.queryByRole('table', { name: 'Selisih nilai' })).toBeNull()
  })

  it('has an empty state, shows errors and exports with the current filters', async () => {
    auditData = { items: [], total: 0 }
    as(<AuditLog />)
    expect(await screen.findByText('Tidak ada catatan untuk filter ini.')).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Aksi'), { target: { value: 'reject' } })
    dl.downloadExport.mockResolvedValueOnce()
    fireEvent.click(screen.getByRole('button', { name: 'Ekspor Excel' }))
    await waitFor(() => expect(dl.downloadExport).toHaveBeenCalledWith('/audit-logs/export', { action: 'reject' }, 'audit-log.xlsx'))
    dl.downloadExport.mockRejectedValueOnce({ response: { data: { error: 'tidak boleh' } } })
    fireEvent.click(screen.getByRole('button', { name: 'Ekspor Excel' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('tidak boleh')
  })
})

const report = (over = {}) => ({
  kind: 'penerimaan', title: 'Laporan Penerimaan Sampah', group_label: 'Kategori', columns: ['Wilayah', 'Asal / Kecamatan'],
  date_from: '2026-11-10', date_to: '2026-11-10', trips: 3, net_kg: 18500,
  groups: [
    { name: 'Fresh Waste', trips: 2, net_kg: 14500, pct: 78.38, rows: [{ d1: 'JAKARTA BARAT', d2: 'CENGKARENG', trips: 2, net_kg: 14500, pct: 78.38 }] },
    { name: 'TPS 3R', trips: 1, net_kg: 4000, pct: 21.62, rows: [{ d1: 'JAKARTA TIMUR', d2: 'CAKUNG', trips: 1, net_kg: 4000, pct: 21.62 }] },
  ],
  ...over,
})
const lastReport = () => api.get.mock.calls.filter(([u]) => u.startsWith('/reports/')).at(-1)

describe('Laporan page', () => {
  beforeEach(() => {
    api.get.mockImplementation((url) => (url.startsWith('/reports/') ? Promise.resolve({ data: report() }) : Promise.reject(new Error('unexpected ' + url))))
  })

  it('shows tonnage in tons, trips and share per category with subtotals and a total', async () => {
    as(<Laporan />)
    const table = await screen.findByRole('table', { name: 'Laporan Penerimaan Sampah' })
    expect(within(table).getByText('CENGKARENG')).toBeInTheDocument()
    expect(within(table).getAllByText('14,50').length).toBe(2) // 14500 kg: detail row and subtotal
    expect(within(table).getAllByText('78,38%').length).toBe(2) // detail row and subtotal
    expect(within(table).getByText('Subtotal TPS 3R')).toBeInTheDocument()
    const total = within(table).getByText('Total').closest('tr')
    expect(total).toHaveTextContent('18,50')
    expect(total).toHaveTextContent('100,00%')
    const today = todayJakarta()
    expect(lastReport()).toEqual(['/reports/penerimaan/', { params: { date_from: today, date_to: today } }])
  })

  it('switches report kind, period and shift', async () => {
    as(<Laporan />)
    await screen.findByRole('table', { name: 'Laporan Penerimaan Sampah' })
    fireEvent.click(screen.getByRole('tab', { name: 'Hasil Produksi' }))
    await waitFor(() => expect(lastReport()[0]).toBe('/reports/produksi/'))
    fireEvent.click(screen.getByRole('button', { name: 'Bulan ini' }))
    fireEvent.change(screen.getByLabelText('Shift'), { target: { value: '2' } })
    const today = todayJakarta()
    await waitFor(() => expect(lastReport()[1].params).toEqual({ date_from: `${today.slice(0, 7)}-01`, date_to: today, shift: '2' }))
    fireEvent.change(screen.getByLabelText('Dari tanggal'), { target: { value: '2026-01-05' } })
    await waitFor(() => expect(lastReport()[1].params.date_from).toBe('2026-01-05'))
  })

  it('says so when the period has no data, and shows errors', async () => {
    api.get.mockImplementation(() => Promise.resolve({ data: report({ groups: [], trips: 0, net_kg: 0 }) }))
    as(<Laporan />)
    expect(await screen.findByText('Tidak ada data pada periode ini.')).toBeInTheDocument()
    api.get.mockImplementation(() => Promise.reject({ response: { data: { error: 'tanggal akhir tidak boleh sebelum tanggal awal' } } }))
    fireEvent.click(screen.getByRole('button', { name: 'Minggu ini' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('tanggal akhir')
  })

  it('exports the report for the chosen period', async () => {
    dl.downloadExport.mockResolvedValue()
    as(<Laporan />)
    await screen.findByRole('table', { name: 'Laporan Penerimaan Sampah' })
    fireEvent.click(screen.getByRole('tab', { name: 'Pengiriman' }))
    await waitFor(() => expect(lastReport()[0]).toBe('/reports/pengiriman/'))
    fireEvent.click(screen.getByRole('button', { name: 'Ekspor Excel' }))
    const today = todayJakarta()
    await waitFor(() => expect(dl.downloadExport).toHaveBeenCalledWith('/reports/pengiriman/export', { date_from: today, date_to: today }, 'laporan-pengiriman.xlsx'))
  })
})
