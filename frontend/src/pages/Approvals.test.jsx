import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../api.js', () => ({ api, errorMessage: (e) => e?.response?.data?.error || 'error', errorField: () => undefined }))

import { AuthContext } from '../auth.jsx'
import Layout from '../components/Layout.jsx'
import { Route, Routes } from 'react-router-dom'
import Approvals from './Approvals.jsx'

const row = (over = {}) => ({
  id: 1, kind: 'receipt', tx_id: 5, tx_date: '2026-11-10', tx_summary: 'Fresh Waste - B 9204 PJA - 7250 kg', action: 'edit', reason: 'salah plat',
  status: 'menunggu_spv', requester: 'Andi', requester_id: 3, requester_role: 'weighing_admin', spv_by: null, spv_at: null, spv_note: '',
  pengawas_by: null, pengawas_at: null, pengawas_note: '', expires_at: null, used_at: null, created_at: '2026-11-11T09:00:00+07:00', ...over,
})
let data
const as = (role, ui = <Approvals />) =>
  render(
    <AuthContext.Provider value={{ user: { id: 1, role, full_name: 'X' }, loading: false, logout: vi.fn() }}>
      <MemoryRouter>{ui}</MemoryRouter>
    </AuthContext.Provider>,
  )

beforeEach(() => {
  vi.clearAllMocks()
  data = { inbox: [row()], mine: [], history: [] }
  api.get.mockImplementation((url, opts) => Promise.resolve({ data: url === '/edit-requests/count' ? { badge: 3 } : data[opts.params.scope] }))
  api.post.mockResolvedValue({ data: {} })
})

describe('Menunggu Persetujuan', () => {
  it('offers each role only its own tabs', async () => {
    const tabs = async (role) => {
      const { unmount } = as(role)
      await screen.findByRole('tablist')
      const names = screen.getAllByRole('tab').map((t) => t.textContent)
      unmount()
      return names
    }
    expect(await tabs('plant_head')).toEqual(['Perlu keputusan saya', 'Permohonan saya', 'Riwayat'])
    expect(await tabs('plant_manager')).toEqual(['Perlu keputusan saya', 'Riwayat'])
    expect(await tabs('weighing_admin')).toEqual(['Permohonan saya'])
  })

  it('shows the inbox with the request details and approves with an optional note', async () => {
    as('plant_head')
    const table = await screen.findByRole('table', { name: 'Perlu keputusan saya' })
    expect(within(table).getByText('Andi')).toBeInTheDocument()
    expect(within(table).getByText('salah plat')).toBeInTheDocument()
    expect(within(table).getByText('Fresh Waste - B 9204 PJA - 7250 kg')).toBeInTheDocument()
    fireEvent.click(within(table).getByRole('button', { name: 'Setujui' }))
    const form = await screen.findByRole('form', { name: 'Keputusan' })
    fireEvent.change(within(form).getByLabelText(/Catatan/), { target: { value: 'ok' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Setujui' }))
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('/edit-requests/1/decision', { decision: 'approve', note: 'ok' }))
  })

  it('a rejection must carry a reason', async () => {
    as('plant_manager')
    fireEvent.click(await screen.findByRole('button', { name: 'Tolak' }))
    const form = await screen.findByRole('form', { name: 'Keputusan' })
    expect(form).toHaveAttribute('novalidate')
    expect(within(form).getByLabelText(/Alasan penolakan/)).toBeRequired()
    // Empty or blank: Indonesian message, nothing is sent, and typing clears the message.
    fireEvent.click(within(form).getByRole('button', { name: 'Tolak' }))
    expect(screen.getByText('Alasan penolakan wajib diisi')).toBeInTheDocument()
    fireEvent.change(within(form).getByLabelText(/Alasan penolakan/), { target: { value: '   ' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Tolak' }))
    expect(api.post).not.toHaveBeenCalled()
    fireEvent.change(within(form).getByLabelText(/Alasan penolakan/), { target: { value: 'tidak perlu' } })
    expect(screen.queryByText('Alasan penolakan wajib diisi')).not.toBeInTheDocument()
    fireEvent.click(within(form).getByRole('button', { name: 'Tolak' }))
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('/edit-requests/1/decision', { decision: 'reject', note: 'tidak perlu' }))
  })

  it('shows the server error when a decision is refused', async () => {
    api.post.mockRejectedValue({ response: { data: { error: 'permohonan ini sudah tidak menunggu keputusan' } } })
    as('plant_head')
    fireEvent.click(await screen.findByRole('button', { name: 'Setujui' }))
    fireEvent.click(within(await screen.findByRole('form', { name: 'Keputusan' })).getByRole('button', { name: 'Setujui' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('sudah tidak menunggu keputusan')
  })

  it('"my requests" shows the decision of each stage, the rejection reason and the expiry', async () => {
    data.mine = [
      row({ id: 2, status: 'ditolak', spv_by: 'Budi', spv_at: '2026-11-11T10:00:00+07:00', spv_note: 'bukan salah input' }),
      row({ id: 3, status: 'disetujui', spv_by: 'Budi', spv_at: '2026-11-11T10:00:00+07:00', pengawas_by: 'Citra', pengawas_at: '2026-11-11T11:00:00+07:00', expires_at: '2026-11-12T11:00:00+07:00' }),
    ]
    as('weighing_admin')
    const table = await screen.findByRole('table', { name: 'Permohonan saya' })
    expect(within(table).getByText(/SPV Budi: menolak - bukan salah input/)).toBeInTheDocument()
    expect(within(table).getByText('Disetujui, siap dipakai')).toBeInTheDocument()
    expect(within(table).getByText(/Berlaku sampai 12\/11\/2026 11:00/)).toBeInTheDocument()
    expect(within(table).queryByRole('button', { name: 'Setujui' })).not.toBeInTheDocument()
  })

  it('shows an empty state', async () => {
    data.inbox = []
    as('plant_head')
    expect(await screen.findByText('Tidak ada permohonan.')).toBeInTheDocument()
  })
})

describe('menu badge', () => {
  const layout = (role) =>
    as(role, (
      <Routes>
        <Route element={<Layout />}>
          <Route path="*" element={<p>isi</p>} />
        </Route>
      </Routes>
    ))

  it('shows the number on Menunggu Persetujuan for operators', async () => {
    layout('plant_head')
    expect(await screen.findByLabelText('3 permohonan')).toBeInTheDocument()
  })

  it('Pelihat has no such menu item and never asks for the count', async () => {
    layout('viewer')
    await screen.findByText('isi')
    expect(screen.queryByText('Menunggu Persetujuan')).not.toBeInTheDocument()
    expect(api.get).not.toHaveBeenCalled()
  })
})
