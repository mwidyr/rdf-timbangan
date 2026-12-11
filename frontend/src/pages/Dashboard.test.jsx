import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const get = vi.hoisted(() => vi.fn())
vi.mock('../api.js', () => ({ api: { get: get }, errorMessage: (e) => e.message, errorField: () => undefined }))

import { AuthContext } from '../auth.jsx'
import { resetDashboardFilters } from '../dashboard/useDashboard.js'
import Beranda from './Beranda.jsx'
import Monitoring from './Monitoring.jsx'

const agg = (net_kg, trips) => ({ net_kg, trips })
const zero = agg(0, 0)
const figures = (o = {}) => ({ fresh_waste: zero, waste_in: zero, rdf_msw: zero, rdf_lfw: zero, delivered: zero, lfw_feed: zero, residue: zero, receipts: zero, outputs: zero, ...o })

// Same numbers as the backend test: 14.500 kg Fresh Waste in two trips, and so on.
const DASH = {
  period: { date_from: '2026-11-10', date_to: '2026-11-10', granularity: 'day' },
  totals: figures({ fresh_waste: agg(14500, 2), waste_in: agg(18500, 3), rdf_msw: agg(35760, 2), rdf_lfw: agg(5000, 1), delivered: agg(17880, 1), residue: agg(17880, 1), receipts: agg(18500, 3), outputs: agg(76520, 5) }),
  plants: {
    msw: { raw_material: agg(18500, 3), residue: zero, rdf: agg(35760, 2) },
    lfw: { raw_material: zero, residue: agg(17880, 1), rdf: agg(5000, 1) },
  },
  by_driver: [{ driver: 'YAHYA', net_kg: 76520, trips: 5 }, { driver: 'BUDI', net_kg: 10000, trips: 1 }],
  shifts: [
    { shift: 1, ...figures({ fresh_waste: agg(7250, 1), rdf_msw: agg(17880, 1) }) },
    { shift: 2, ...figures({ fresh_waste: agg(7250, 1), rdf_msw: agg(17880, 1), rdf_lfw: agg(5000, 1), delivered: agg(17880, 1) }) },
    { shift: 3, ...figures() },
  ],
  efficiency_pct: 220.32, operating_days: 1,
  trends: {
    receipts: [{ bucket: '2026-11-10', series: 'Fresh Waste', net_kg: 14500, trips: 2 }],
    production: [{ bucket: '2026-11-10', series: 'RDF MSW', net_kg: 35760, trips: 2 }],
    deliveries: [{ bucket: '2026-11-10', series: 'PT. INDOCEMENT TUNGGAL PRAKARSA', net_kg: 17880, trips: 1 }],
  },
  by_region: [{ region: 'JAKARTA BARAT', origin: 'CENGKARENG', net_kg: 14500, trips: 2 }],
  production_by_category: [{ flow: 'production', category: 'RDF MSW', net_kg: 35760, trips: 2 }],
  deliveries_by_offtaker: [{ offtaker: 'PT. INDOCEMENT TUNGGAL PRAKARSA', product: 'RDF MSW', net_kg: 17880, trips: 1 }],
  targets: { waste_in_kg: 40000, rdf_produced_kg: null, rdf_delivered_kg: 0, operating_days: 30, daily_rdf_msw_kg: 70000, daily_rdf_lfw_kg: null, daily_trips: 10, daily_vehicles: 6, efficiency_pct: 90 },
  stock: [{ location_id: 1, location: 'GUDANG BARU', opening_kg: 10000, opening_date: '2026-11-05', in_kg: 58640, in_trips: 4, moved_in_kg: 0, stock_kg: 68640 }, { location_id: 2, location: 'PLTSA', opening_kg: 0, opening_date: null, in_kg: 0, in_trips: 0, moved_in_kg: 0, stock_kg: 0 }],
  stock_total_kg: 68640,
  latest: [{ kind: 'receipt', id: 1, tx_date: '2026-11-10', shift: 1, time_in: '2026-11-10T09:00:00+07:00', time_out: '2026-11-10T09:20:00+07:00', category: 'Fresh Waste', plate_no: 'B 9204 PJA', place: 'CENGKARENG', weight_in_kg: 12480, weight_out_kg: 5230, net_kg: 7250, operator_in: 'ANDI', verification_status: 'belum_diverifikasi' }],
}
const NOTARGETS = { waste_in_kg: null, rdf_produced_kg: null, rdf_delivered_kg: null, operating_days: null, daily_rdf_msw_kg: null, daily_rdf_lfw_kg: null, daily_trips: null, daily_vehicles: null, efficiency_pct: 90 }
const EMPTY = { ...DASH, plants: { msw: { raw_material: zero, residue: zero, rdf: zero }, lfw: { raw_material: zero, residue: zero, rdf: zero } }, by_driver: [], targets: NOTARGETS, stock: [], stock_total_kg: 0, totals: figures(), shifts: [1, 2, 3].map((shift) => ({ shift, ...figures() })), efficiency_pct: null, operating_days: 0, trends: { receipts: [], production: [], deliveries: [] }, by_region: [], production_by_category: [], deliveries_by_offtaker: [], latest: [] }

const masters = { 'receipt-categories': [{ id: 1, name: 'Fresh Waste', is_active: true }], regions: [{ id: 1, name: 'JAKARTA BARAT', is_active: true }], origins: [{ id: 1, name: 'CENGKARENG', region_id: 1, is_active: true }], locations: [], 'production-lines': [] }

const REGIONS = {
  date_from: '2026-11-10', date_to: '2026-11-10',
  categories: [
    { category: 'Fresh Waste', total: agg(14500, 2), regions: [{ region: 'JAKARTA BARAT', net_kg: 14500, trips: 2, origins: [{ origin: 'CENGKARENG', net_kg: 14500, trips: 2 }] }] },
    { category: 'TPS 3R', total: agg(4000, 1), regions: [{ region: 'JAKARTA TIMUR', net_kg: 4000, trips: 1, origins: [{ origin: 'CAKUNG', net_kg: 4000, trips: 1 }] }] },
  ],
}

function answer(dash) {
  get.mockImplementation((url) => Promise.resolve({ data: url === '/dashboard/regions' ? REGIONS : url.startsWith('/master/') ? masters[url.split('/')[2]] : dash }))
}
function renderPage(page, role = 'plant_manager') {
  const value = { user: { id: 1, role, full_name: 'X' }, loading: false }
  return render(
    <AuthContext.Provider value={value}>
      <MemoryRouter>{page}</MemoryRouter>
    </AuthContext.Provider>,
  )
}
const userEvent = {
  selectOptions: (el, value) => fireEvent.change(el, { target: { value } }),
  click: (el) => fireEvent.click(el),
}
const dashCalls = () => get.mock.calls.filter((c) => c[0] === '/dashboard')

beforeEach(() => {
  get.mockReset()
  resetDashboardFilters()
})

describe('Beranda', () => {
  it('shows the Bahan Baku, Residu and Hasil Produksi blocks per plant and marks empty cards as not yet in the dashboard', async () => {
    answer(DASH)
    renderPage(<Beranda />)
    const msw = await screen.findByTestId('block-msw')
    expect(within(within(msw).getByTestId('msw-raw')).getByText('18,50')).toBeInTheDocument()
    expect(within(within(msw).getByTestId('msw-rdf')).getByText('35,76')).toBeInTheDocument()
    expect(within(within(msw).getByTestId('msw-residue')).getByText('Belum Masuk Dashboard')).toBeInTheDocument()
    const lfw = screen.getByTestId('block-lfw')
    expect(within(within(lfw).getByTestId('lfw-residue')).getByText('17,88')).toBeInTheDocument()
    expect(within(within(lfw).getByTestId('lfw-raw')).getByText('Belum Masuk Dashboard')).toHaveAttribute('title', expect.stringContaining('BAHAN BAKU LFW'))
  })

  it('Gabungan keeps the combined row named "MSW dan LFW" above both blocks; one plant shows only its block', async () => {
    answer(DASH)
    renderPage(<Beranda />)
    await screen.findByTestId('block-msw')
    expect(within(screen.getByTestId('both-raw')).getByText('Bahan Baku MSW dan LFW')).toBeInTheDocument()
    expect(within(screen.getByTestId('both-raw')).getByText('18,50')).toBeInTheDocument()
    expect(within(screen.getByTestId('both-residue')).getByText('17,88')).toBeInTheDocument()
    expect(within(screen.getByTestId('both-rdf')).getByText('40,76')).toBeInTheDocument() // 35,76 + 5,00
    fireEvent.click(screen.getByRole('button', { name: 'LFW' }))
    await waitFor(() => expect(screen.queryByTestId('block-msw')).not.toBeInTheDocument())
    expect(screen.getByTestId('block-lfw')).toBeInTheDocument()
    expect(screen.queryByTestId('both-raw')).not.toBeInTheDocument()
  })

  it('shows the Pengiriman panel with ITP and SBI tonnage and trips, SBI at zero when nothing was sent', async () => {
    answer({ ...DASH, deliveries_by_offtaker: [
      { offtaker: 'PT. INDOCEMENT TUNGGAL PRAKARSA', product: 'RDF MSW', net_kg: 17880, trips: 1 },
      { offtaker: 'PT. INDOCEMENT TUNGGAL PRAKARSA', product: 'RDF LFW', net_kg: 5000, trips: 2 },
    ] })
    renderPage(<Beranda />)
    const itp = await screen.findByTestId('ship-ITP')
    expect(within(itp).getByText('22,88')).toBeInTheDocument()
    expect(within(itp).getByText('3')).toBeInTheDocument()
    const sbi = screen.getByTestId('ship-SBI')
    expect(within(sbi).getByText('0,00')).toBeInTheDocument()
  })

  it('opens Penerimaan Wilayah for every role without touching the shared plant filter', async () => {
    answer(DASH)
    renderPage(<Beranda />, 'viewer')
    await screen.findByTestId('card-fresh')
    expect(screen.queryByRole('button', { name: 'MSW' })).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Penerimaan Wilayah' }))
    const fw = await screen.findByTestId('wilayah-Fresh Waste')
    expect(within(fw).getByText('CENGKARENG')).toBeInTheDocument()
    expect(within(fw).getByRole('table', { name: 'JAKARTA BARAT' })).toBeInTheDocument()
    expect(within(screen.getByTestId('wilayah-TPS 3R')).getByText('CAKUNG')).toBeInTheDocument()
    expect(within(screen.getByTestId('wilayah-total')).getByText('14,50')).toBeInTheDocument()
    expect(screen.getByText('100,00%')).toBeInTheDocument() // Barat is the only region with Fresh Waste
    expect(get.mock.calls.some((c) => c[0] === '/dashboard/regions' && !c[1])).toBe(true) // today only, no date param
    fireEvent.click(screen.getByRole('button', { name: 'Ringkasan' }))
    expect(await screen.findByTestId('block-msw')).toBeInTheDocument()
  })

  it('lets Pengawas and SPV pick the plant and sends it to the API; other roles have no control', async () => {
    answer(DASH)
    const { unmount } = renderPage(<Beranda />)
    await screen.findByTestId('card-fresh')
    expect(screen.getByRole('button', { name: 'Gabungan' })).toHaveAttribute('aria-pressed', 'true')
    fireEvent.click(screen.getByRole('button', { name: 'LFW' }))
    await waitFor(() => expect(dashCalls().at(-1)[1].params.plant).toBe('lfw'))
    expect(screen.getByRole('button', { name: 'LFW' })).toHaveAttribute('aria-pressed', 'true')
    unmount()
    resetDashboardFilters()
    renderPage(<Beranda />, 'viewer')
    await screen.findByTestId('card-fresh')
    expect(screen.queryByRole('button', { name: 'Gabungan' })).not.toBeInTheDocument()
  })

  it('shows the four cards and the per-shift table with a total row', async () => {
    answer(DASH)
    renderPage(<Beranda />)
    const fresh = await screen.findByTestId('card-fresh')
    expect(within(fresh).getByText('14,50')).toBeInTheDocument()
    expect(within(fresh).getByText('2 ritase')).toBeInTheDocument()
    expect(within(screen.getByTestId('card-msw')).getByText('35,76')).toBeInTheDocument()
    expect(within(screen.getByTestId('card-lfw')).getByText('5,00')).toBeInTheDocument()
    expect(within(screen.getByTestId('card-delivered')).getByText('17,88')).toBeInTheDocument()

    const table = screen.getByRole('table', { name: 'Ringkasan per Shift' })
    expect(within(table).getAllByRole('row')).toHaveLength(2 + 3 + 1) // two header rows, three shifts, total
    const total = within(table).getByText('Total').closest('tr')
    expect(within(total).getByText('14,50')).toBeInTheDocument()
  })

  it('asks the API for the chosen date and shift', async () => {
    answer(DASH)
    renderPage(<Beranda />)
    await screen.findByTestId('card-fresh')
    fireEvent.change(screen.getByLabelText('Tanggal'), { target: { value: '2026-11-10' } })
    await userEvent.selectOptions(screen.getByLabelText('Shift'), '2')
    await waitFor(() => {
      const last = dashCalls().at(-1)[1].params
      expect(last).toMatchObject({ date_from: '2026-11-10', date_to: '2026-11-10', shift: '2' })
    })
  })

  it('shows an empty state instead of blank numbers when the day has no transactions', async () => {
    answer(EMPTY)
    renderPage(<Beranda />)
    expect(await screen.findByText('Belum ada transaksi pada periode ini.')).toBeInTheDocument()
    expect(within(screen.getByTestId('card-fresh')).getByText('0,00')).toBeInTheDocument()
  })

  it('keeps the last numbers on screen and says so when a refresh fails', async () => {
    answer(DASH)
    renderPage(<Beranda />)
    await screen.findByTestId('card-fresh')
    get.mockImplementation(() => Promise.reject(new Error('Server tidak terjangkau.')))
    await userEvent.click(screen.getByRole('button', { name: 'Muat ulang' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Server tidak terjangkau. Menampilkan data terakhir.')
    expect(screen.getByTestId('card-fresh')).toBeInTheDocument()
  })
})

describe('Monitoring', () => {
  it('ranks internal drivers by trips and shows the plant control to Pengawas', async () => {
    answer(DASH)
    renderPage(<Monitoring />)
    const table = await screen.findByRole('table', { name: 'KPI Pengemudi Internal' })
    const rows = within(table).getAllByRole('row').slice(1)
    expect(within(rows[0]).getByText('YAHYA')).toBeInTheDocument()
    expect(within(rows[0]).getByText('5')).toBeInTheDocument()
    expect(within(rows[1]).getByText('BUDI')).toBeInTheDocument()
    expect(screen.getByRole('group', { name: 'Plant' })).toBeInTheDocument()
  })

  it('shows KPI cards, trend charts, efficiency with its formula, and tables', async () => {
    answer(DASH)
    renderPage(<Monitoring />)
    expect(within(await screen.findByTestId('kpi-waste')).getByText('18,50')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-rdf')).getByText('40,76')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-delivered')).getByText('17,88')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-days')).getByText('1')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Tren penerimaan sampah (ton)' })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Tren produksi RDF (ton)' })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Tren pengiriman RDF (ton)' })).toBeInTheDocument()
    expect(within(screen.getByTestId('efficiency')).getByText('220,32%')).toBeInTheDocument()
    expect(screen.getByText(/Sampah Masuk x 100/)).toBeInTheDocument()
    const region = screen.getByRole('table', { name: 'Penerimaan per Wilayah' })
    expect(within(region).getByText('100%')).toBeInTheDocument()
    expect(screen.getByRole('table', { name: 'Pengiriman per Offtaker' })).toBeInTheDocument()
  })

  it('shows target and achievement where a target exists, and "belum diatur" where it does not (H-07)', async () => {
    answer(DASH)
    renderPage(<Monitoring />)
    await screen.findByTestId('kpi-waste')
    // 18,50 of 40,00 ton = 46,25%
    expect(within(screen.getByTestId('kpi-waste')).getByText('Target 40,00 ton - tercapai 46,25%')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-rdf')).getByText('Target belum diatur')).toBeInTheDocument()
    // a target of exactly 0 is a target, but a percentage of it would divide by zero: none is shown
    expect(within(screen.getByTestId('kpi-delivered')).getByText('Target 0,00 ton')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-days')).getByText('/ 30 hari')).toBeInTheDocument()
    expect(within(screen.getByTestId('ritase')).getByText('Target 6 kendaraan - tercapai 50%')).toBeInTheDocument()
    expect(within(screen.getByTestId('ritase')).getByText('Target 10 ritase - tercapai 50%')).toBeInTheDocument()
    expect(within(screen.getByTestId('efficiency')).getByText('Target efisiensi 90%')).toBeInTheDocument()
    // production progress: 35,76 of 70,00 ton = 51,09%; LFW has no target
    expect(screen.getByTestId('progress')).toHaveTextContent('dari target 70,00 ton (51,09%)')
    expect(screen.getByTestId('progress')).toHaveTextContent('RDF LFW 5,00 ton (target belum diatur)')
  })

  it('never shows a 0% achievement when no targets are set', async () => {
    answer(EMPTY)
    renderPage(<Monitoring />)
    await screen.findByTestId('kpi-waste')
    expect(within(screen.getByTestId('kpi-waste')).getByText('Target belum diatur')).toBeInTheDocument()
    expect(within(screen.getByTestId('kpi-days')).getByText('Target belum diatur')).toBeInTheDocument()
    expect(screen.queryByText(/tercapai/)).not.toBeInTheDocument()
  })

  it('lists stock per location with the total', async () => {
    answer(DASH)
    renderPage(<Monitoring />)
    const table = await screen.findByRole('table', { name: 'Stok per Lokasi' })
    expect(within(table).getByText('GUDANG BARU').closest('tr')).toHaveTextContent('68,64')
    expect(within(table).getByText('PLTSA').closest('tr')).toHaveTextContent('0,00')
    expect(within(table).getByText('Total').closest('tr')).toHaveTextContent('68,64')
    expect(screen.getByText(/sisa stok 68,64 ton/)).toBeInTheDocument()
  })

  it('does not divide by zero: efficiency shows a dash and an explanation when nothing was received', async () => {
    answer(EMPTY)
    renderPage(<Monitoring />)
    const card = await screen.findByTestId('efficiency')
    expect(within(card).getByText('-')).toBeInTheDocument()
    expect(within(card).getByText('Belum ada sampah masuk pada periode ini.')).toBeInTheDocument()
    expect(screen.getAllByText('Belum ada data pada periode ini.')).toHaveLength(3)
  })

  it('sends every filter to the API and resets the origin when the region changes', async () => {
    answer(DASH)
    renderPage(<Monitoring />)
    await screen.findByTestId('kpi-waste')
    await userEvent.selectOptions(screen.getByLabelText('Tampilan'), 'week')
    await userEvent.selectOptions(screen.getByLabelText('Wilayah'), '1')
    await userEvent.selectOptions(await screen.findByLabelText('Kecamatan / asal'), '1')
    await userEvent.selectOptions(screen.getByLabelText('Jenis sampah'), '1')
    await waitFor(() => expect(dashCalls().at(-1)[1].params).toMatchObject({ granularity: 'week', region_id: '1', origin_id: '1', receipt_category_id: '1' }))
    await userEvent.selectOptions(screen.getByLabelText('Wilayah'), '')
    await waitFor(() => expect(dashCalls().at(-1)[1].params.origin_id).toBeUndefined())
  })

  it('period presets set the date range', async () => {
    answer(DASH)
    renderPage(<Monitoring />)
    await screen.findByTestId('kpi-waste')
    await userEvent.click(screen.getByRole('button', { name: 'Tahun ini' }))
    await waitFor(() => {
      const p = dashCalls().at(-1)[1].params
      expect(p.date_from.endsWith('-01-01')).toBe(true)
      expect(p.granularity).toBe('month')
    })
  })

  it('shows the latest weighings to operators but not to Pelihat', async () => {
    answer(DASH)
    const { unmount } = renderPage(<Monitoring />)
    expect(within(await screen.findByRole('table', { name: 'Data Timbangan Terbaru' })).getByText('B 9204 PJA')).toBeInTheDocument()
    unmount()
    resetDashboardFilters()
    renderPage(<Monitoring />, 'viewer')
    await screen.findByTestId('kpi-waste')
    expect(screen.queryByText('Data Timbangan Terbaru')).not.toBeInTheDocument()
  })

  it('filters are kept when moving from Monitoring to Beranda', async () => {
    answer(DASH)
    const { unmount } = renderPage(<Monitoring />)
    await screen.findByTestId('kpi-waste')
    await userEvent.selectOptions(screen.getByLabelText('Shift'), '3')
    unmount()
    renderPage(<Beranda />)
    expect(await screen.findByLabelText('Shift')).toHaveValue('3')
  })
})
