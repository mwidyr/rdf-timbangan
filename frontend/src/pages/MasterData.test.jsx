import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const store = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), patch: vi.fn() }))
vi.mock('../api.js', () => ({
  api: store,
  errorMessage: (err) => err?.response?.data?.error || 'error',
  errorField: () => undefined,
}))

import MasterData from './MasterData.jsx'

const drivers = [
  { id: 1, name: 'YAHYA', is_active: true, sort_order: 1 },
  { id: 2, name: 'SURYANA', is_active: false, sort_order: 2 },
]
const regions = [{ id: 10, name: 'JAKARTA BARAT', is_active: true, sort_order: 1 }]
const origins = [{ id: 5, name: 'CENGKARENG', is_active: true, sort_order: 1, region_id: 10, kind: 'kecamatan' }]

beforeEach(() => {
  vi.clearAllMocks()
  store.get.mockImplementation((url) => {
    if (url === '/master/regions/') return Promise.resolve({ data: regions })
    if (url === '/master/origins/') return Promise.resolve({ data: origins })
    if (url === '/master/drivers/') return Promise.resolve({ data: drivers })
    return Promise.resolve({ data: [] })
  })
  store.post.mockResolvedValue({ data: {} })
  store.patch.mockResolvedValue({ data: {} })
})

const openTab = async (name) => {
  fireEvent.click(screen.getByRole('tab', { name }))
  await waitFor(() => expect(store.get).toHaveBeenCalled())
}

describe('Master Data page', () => {
  it('offers a tab for every master data type', async () => {
    render(<MasterData />)
    const tabs = screen.getAllByRole('tab').map((t) => t.textContent)
    expect(tabs).toEqual(['Wilayah', 'Asal / Kecamatan', 'Kategori Penerimaan', 'Kategori Produksi', 'Tipe Kendaraan', 'Pengemudi', 'Lokasi & Tujuan', 'Line Produksi'])
    await screen.findByText('JAKARTA BARAT') // the first tab (regions) loads on open
  })

  it('hides inactive rows until asked, then shows them', async () => {
    render(<MasterData />)
    await openTab('Pengemudi')
    await screen.findByText('YAHYA')
    expect(screen.queryByText('SURYANA')).not.toBeInTheDocument()
    fireEvent.click(screen.getByLabelText('Tampilkan yang nonaktif'))
    expect(screen.getByText('SURYANA')).toBeInTheDocument()
  })

  it('adds an entry with the typed name', async () => {
    render(<MasterData />)
    await openTab('Pengemudi')
    await screen.findByText('YAHYA')
    fireEvent.change(screen.getByLabelText('Nama baru'), { target: { value: 'Budi' } })
    fireEvent.click(screen.getByRole('button', { name: 'Tambah' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/master/drivers/', { name: 'Budi', is_internal: false }))
  })

  it('marks a driver as internal for the driver KPI', async () => {
    render(<MasterData />)
    await openTab('Pengemudi')
    const row = (await screen.findByText('YAHYA')).closest('tr')
    fireEvent.click(within(row).getByLabelText('Internal (KPI) YAHYA'))
    await waitFor(() => expect(store.patch).toHaveBeenCalledWith('/master/drivers/1', { is_internal: true }))
  })

  it('deactivates and reactivates through PATCH', async () => {
    render(<MasterData />)
    await openTab('Pengemudi')
    const row = (await screen.findByText('YAHYA')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Nonaktifkan' }))
    await waitFor(() => expect(store.patch).toHaveBeenCalledWith('/master/drivers/1', { is_active: false }))
  })

  it('renames an entry', async () => {
    render(<MasterData />)
    await openTab('Pengemudi')
    const row = (await screen.findByText('YAHYA')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Ubah nama' }))
    fireEvent.change(screen.getByLabelText('Nama'), { target: { value: 'YAHYA S' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    await waitFor(() => expect(store.patch).toHaveBeenCalledWith('/master/drivers/1', { name: 'YAHYA S' }))
  })

  it('does not offer to save a rename that changes nothing, and hides the row actions while editing', async () => {
    render(<MasterData />)
    await openTab('Pengemudi')
    const row = (await screen.findByText('YAHYA')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Ubah nama' }))
    expect(screen.getByRole('button', { name: 'Simpan' })).toBeDisabled()
    expect(screen.queryByRole('button', { name: 'Nonaktifkan' })).not.toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Nama'), { target: { value: '  YAHYA ' } })
    expect(screen.getByRole('button', { name: 'Simpan' })).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Nama'), { target: { value: 'YAHYA S' } })
    expect(screen.getByRole('button', { name: 'Simpan' })).toBeEnabled()
  })

  it('lets an origin be assigned to a region, or to none', async () => {
    render(<MasterData />)
    await openTab('Asal / Kecamatan')
    const row = (await screen.findByText('CENGKARENG')).closest('tr')
    const select = within(row).getByLabelText('Wilayah CENGKARENG')
    expect(select).toHaveValue('10')
    fireEvent.change(select, { target: { value: '' } })
    await waitFor(() => expect(store.patch).toHaveBeenCalledWith('/master/origins/5', { region_id: null }))
  })

  it('creates an origin with a region and kind', async () => {
    render(<MasterData />)
    await openTab('Asal / Kecamatan')
    await screen.findByText('CENGKARENG')
    fireEvent.change(screen.getByLabelText('Nama baru'), { target: { value: 'Asal Baru' } })
    fireEvent.change(screen.getByLabelText('Wilayah (baru)'), { target: { value: '10' } })
    fireEvent.click(screen.getByRole('button', { name: 'Tambah' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/master/origins/', { name: 'Asal Baru', region_id: 10, kind: 'kecamatan' }))
  })

  it('shows the server error, such as a duplicate name', async () => {
    store.post.mockRejectedValueOnce({ response: { status: 409, data: { error: 'nama sudah ada' } } })
    render(<MasterData />)
    await openTab('Pengemudi')
    await screen.findByText('YAHYA')
    fireEvent.change(screen.getByLabelText('Nama baru'), { target: { value: 'yahya' } })
    fireEvent.click(screen.getByRole('button', { name: 'Tambah' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('nama sudah ada')
  })
})
