import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const get = vi.hoisted(() => vi.fn())
const put = vi.hoisted(() => vi.fn())
vi.mock('../api.js', () => ({
  api: { get, put },
  errorMessage: (e) => e.message,
  errorField: (e) => e.field,
}))

import { AuthContext } from '../auth.jsx'
import Stock from './Stock.jsx'
import Targets from './Targets.jsx'

const STOCK = {
  date: '2026-11-10', total_kg: 68640,
  items: [
    { location_id: 1, location: 'GUDANG BARU', opening_kg: 10000, opening_date: '2026-11-05', in_kg: 58640, in_trips: 4, moved_in_kg: 3000, stock_kg: 68640 },
    { location_id: 2, location: 'PLTSA', opening_kg: 0, opening_date: null, in_kg: 0, in_trips: 0, moved_in_kg: 0, stock_kg: 0 },
  ],
}
const LOCATIONS = [{ id: 1, name: 'GUDANG BARU', is_storage: true, is_active: true }, { id: 9, name: 'BUNKER MSW', is_storage: false, is_active: true }]

function renderAs(role, page) {
  return render(
    <AuthContext.Provider value={{ user: { id: 1, role, full_name: 'X' }, loading: false }}>
      <MemoryRouter>{page}</MemoryRouter>
    </AuthContext.Provider>,
  )
}

beforeEach(() => {
  get.mockReset()
  put.mockReset()
  get.mockImplementation((url) => {
    if (url === '/stock') return Promise.resolve({ data: STOCK })
    if (url === '/stock/openings/') return Promise.resolve({ data: [{ id: 1, location: 'GUDANG BARU', as_of_date: '2026-11-05', balance_kg: 10000, note: 'fisik', updated_by: 'Budi' }] })
    if (url === '/master/locations/') return Promise.resolve({ data: LOCATIONS })
    if (url.startsWith('/targets/')) return Promise.resolve({ data: { month: '2026-11', targets: { waste_in_kg: 3000000, operating_days: 30, efficiency_pct: 85.5, daily_trips: null } } })
    return Promise.reject(new Error('unexpected ' + url))
  })
})

describe('Stok page', () => {
  it('shows stock per location, zero for an empty location, and the total', async () => {
    renderAs('plant_manager', <Stock />)
    const table = await screen.findByRole('table', { name: 'Stok per Lokasi' })
    const baru = within(table).getByText('GUDANG BARU').closest('tr')
    expect(baru).toHaveTextContent('68.640')
    expect(baru).toHaveTextContent('68,64')
    expect(within(table).getByText('PLTSA').closest('tr')).toHaveTextContent('belum diisi')
    expect(within(table).getByText('Total').closest('tr')).toHaveTextContent('68.640')
  })

  it('saves an opening balance, converting tons to kg, and only offers storage locations', async () => {
    put.mockResolvedValue({ data: {} })
    renderAs('plant_head', <Stock />)
    const form = await screen.findByRole('form', { name: 'Saldo awal' })
    const select = within(form).getByLabelText('Lokasi')
    expect(within(select).queryByText('BUNKER MSW')).not.toBeInTheDocument()
    await waitFor(() => expect(within(select).getByText('GUDANG BARU')).toBeInTheDocument())
    fireEvent.change(select, { target: { value: '1' } })
    fireEvent.change(within(form).getByLabelText('Tanggal'), { target: { value: '2026-11-05' } })
    fireEvent.change(within(form).getByLabelText('Saldo (ton)'), { target: { value: '12.345' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan saldo awal' }))
    await waitFor(() => expect(put).toHaveBeenCalledWith('/stock/openings/', { location_id: 1, as_of_date: '2026-11-05', balance_kg: 12345, note: '' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Saldo awal tersimpan.')
  })

  it('shows the server message when saving fails', async () => {
    put.mockRejectedValue(Object.assign(new Error('lokasi ini bukan lokasi stok'), { field: 'location_id' }))
    renderAs('plant_manager', <Stock />)
    const form = await screen.findByRole('form', { name: 'Saldo awal' })
    await waitFor(() => expect(within(form).getByText('GUDANG BARU')).toBeInTheDocument())
    fireEvent.change(within(form).getByLabelText('Lokasi'), { target: { value: '1' } })
    fireEvent.change(within(form).getByLabelText('Saldo (ton)'), { target: { value: '1' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan saldo awal' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('lokasi ini bukan lokasi stok')
  })

  it('Pelihat and Admin Timbangan see the numbers but no form and never ask for opening balances', async () => {
    for (const role of ['viewer', 'weighing_admin']) {
      get.mockClear()
      const { unmount } = renderAs(role, <Stock />)
      await screen.findByRole('table', { name: 'Stok per Lokasi' })
      expect(screen.queryByRole('form', { name: 'Saldo awal' })).not.toBeInTheDocument()
      expect(get.mock.calls.some((c) => c[0] === '/stock/openings/')).toBe(false)
      unmount()
    }
  })
})

describe('Target page', () => {
  it('loads the month, shows tons for tonnage targets and blank for unset ones', async () => {
    renderAs('plant_manager', <Targets />)
    const form = await screen.findByRole('form', { name: 'Target bulanan' })
    expect(within(form).getByLabelText('Sampah masuk per bulan (ton)')).toHaveValue(3000)
    expect(within(form).getByLabelText('Hari operasi per bulan')).toHaveValue(30)
    expect(within(form).getByLabelText('Target efisiensi (%)')).toHaveValue(85.5)
    expect(within(form).getByLabelText('Target ritase per hari')).toHaveValue(null)
  })

  it('saves tons as kg and empty fields as "not set"', async () => {
    put.mockResolvedValue({ data: {} })
    renderAs('plant_head', <Targets />)
    const form = await screen.findByRole('form', { name: 'Target bulanan' })
    fireEvent.change(within(form).getByLabelText('Target produksi RDF MSW per hari (ton)'), { target: { value: '500' } })
    fireEvent.change(within(form).getByLabelText('Hari operasi per bulan'), { target: { value: '' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan target' }))
    await waitFor(() => expect(put).toHaveBeenCalled())
    const [url, body] = put.mock.calls[0]
    expect(url).toMatch(/^\/targets\/\d{4}-\d{2}\/$/)
    expect(body).toMatchObject({ waste_in_kg: 3000000, daily_rdf_msw_kg: 500000, operating_days: null, daily_trips: null, efficiency_pct: 85.5 })
    expect(await screen.findByRole('status')).toHaveTextContent('Target tersimpan.')
  })

  it('shows the server error', async () => {
    put.mockRejectedValue(Object.assign(new Error('efisiensi harus antara 0 dan 100'), { field: 'efficiency_pct' }))
    renderAs('plant_manager', <Targets />)
    const form = await screen.findByRole('form', { name: 'Target bulanan' })
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan target' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('efisiensi harus antara 0 dan 100')
  })
})
