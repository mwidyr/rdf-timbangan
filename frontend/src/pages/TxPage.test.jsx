import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const store = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn(), patch: vi.fn(), delete: vi.fn() }))
vi.mock('../api.js', () => ({
  api: store,
  errorMessage: (err) => err?.response?.data?.error || 'error',
  errorField: (err) => err?.response?.data?.field,
}))

const dl = vi.hoisted(() => ({ downloadExport: vi.fn() }))
vi.mock('../download.js', () => dl)

import { AuthContext } from '../auth.jsx'
import { todayJakarta } from '../time.js'
import { DELIVERY, PRODUCTION, RECEIPTS } from '../txConfigs.js'
import TxPage from './TxPage.jsx'
import Weighings from './Weighings.jsx'

const masters = {
  '/master/receipt-categories/': [{ id: 1, name: 'Fresh Waste' }, { id: 2, name: 'TPS 3R' }],
  '/master/vehicle-types/': [{ id: 3, name: 'COMPACTOR BESAR' }],
  '/master/regions/': [{ id: 10, name: 'JAKARTA BARAT' }, { id: 11, name: 'JAKARTA TIMUR' }],
  '/master/origins/': [
    { id: 20, name: 'CENGKARENG', region_id: 10 },
    { id: 21, name: 'CAKUNG', region_id: 11 },
    { id: 22, name: 'TPS 3R Cakung', region_id: null },
  ],
  '/master/locations/': [
    { id: 30, name: 'GUDANG BARU', is_offtaker: false },
    { id: 31, name: 'PT. INDOCEMENT TUNGGAL PRAKARSA', is_offtaker: true },
  ],
  '/master/output-categories/': [{ id: 40, name: 'RDF MSW' }],
  '/master/drivers/': [{ id: 50, name: 'YAHYA' }],
  '/master/production-lines/': [{ id: 60, name: 'LINE A' }],
}

const today = todayJakarta()
const receiptRow = (over = {}) => ({
  id: 1, tx_date: today, shift: 1, category_id: 1, category: 'Fresh Waste', vehicle_type_id: 3, vehicle_type: 'COMPACTOR BESAR',
  plate_no: 'B 9204 PJA', door_no: '0845 B', region_id: 10, region: 'JAKARTA BARAT', origin_id: 20, origin: 'CENGKARENG',
  time_in: `${today}T14:20:00+07:00`, time_out: `${today}T14:48:00+07:00`, duration_min: 28, weight_in_kg: 12480, weight_out_kg: 5230, net_kg: 7250,
  note: '', location_id: null, location: null, operator_in: '', operator_out: '', verification_status: 'belum_diverifikasi', ...over,
})
const list = (items, over = {}) => ({ items, total: items.length, page: 1, page_size: 50, summary: { count: items.length, net_kg: items.reduce((a, r) => a + r.net_kg, 0) }, ...over })

function renderPage(ui, role = 'plant_manager') {
  const user = { id: 1, username: role, full_name: role, role }
  return render(
    <AuthContext.Provider value={{ user, loading: false, login: vi.fn(), logout: vi.fn() }}>
      <MemoryRouter>{ui}</MemoryRouter>
    </AuthContext.Provider>,
  )
}

// The list fields are type-to-search dropdowns: open one, then click an entry by its text.
const pick = (scope, label, text) => {
  fireEvent.focus(within(scope).getByLabelText(label))
  fireEvent.mouseDown(within(scope).getByRole('option', { name: text }))
}
const optionsOf = (scope, label) => {
  fireEvent.focus(within(scope).getByLabelText(label))
  return within(scope).getAllByRole('option').map((o) => o.textContent)
}


let listResponse
let myRequests = []
beforeEach(() => {
  vi.clearAllMocks()
  listResponse = list([receiptRow()])
  myRequests = []
  store.get.mockImplementation((url) => Promise.resolve({ data: url === '/edit-requests/' ? myRequests : masters[url] ?? listResponse }))
  store.post.mockResolvedValue({ data: {} })
  store.put.mockResolvedValue({ data: {} })
  store.patch.mockResolvedValue({ data: {} })
  store.delete.mockResolvedValue({ data: {} })
})

const lastListParams = () => store.get.mock.calls.filter(([u]) => !u.startsWith('/master/') && !u.startsWith('/edit-requests')).at(-1)[1].params

describe('transaction list', () => {
  it('shows rows, formatted weights and the total in tons', async () => {
    renderPage(<TxPage config={RECEIPTS} />)
    expect(await screen.findByText('B 9204 PJA')).toBeInTheDocument()
    expect(screen.getByText('12.480')).toBeInTheDocument()
    expect(screen.getByText('7.250')).toBeInTheDocument()
    expect(screen.getByText(/1 transaksi, total netto/)).toHaveTextContent('7,25 ton')
  })

  it('asks the API with the chosen filters and returns to page 1', async () => {
    renderPage(<TxPage config={RECEIPTS} />)
    await screen.findByText('B 9204 PJA')
    fireEvent.change(screen.getByLabelText('Dari tanggal'), { target: { value: '2026-11-10' } })
    fireEvent.change(screen.getByLabelText('Shift'), { target: { value: '3' } })
    fireEvent.change(screen.getByLabelText('Kategori'), { target: { value: '2' } })
    fireEvent.change(screen.getByLabelText('Cari plat / no. pintu'), { target: { value: '9204' } })
    await waitFor(() => expect(lastListParams()).toMatchObject({ date_from: '2026-11-10', shift: '3', category_id: '2', q: '9204', page: 1 }))
  })

  it('narrows the origin filter to the chosen region and drops an origin from another region', async () => {
    renderPage(<TxPage config={RECEIPTS} />)
    await screen.findByText('B 9204 PJA')
    const asal = () => screen.getByLabelText('Asal / Kecamatan')
    fireEvent.change(asal(), { target: { value: '21' } }) // CAKUNG, Jakarta Timur
    fireEvent.change(screen.getByLabelText('Wilayah'), { target: { value: '10' } }) // Jakarta Barat
    const names = within(asal()).getAllByRole('option').map((o) => o.textContent)
    expect(names).toContain('CENGKARENG')
    expect(names).toContain('TPS 3R Cakung') // no region: always offered
    expect(names).not.toContain('CAKUNG')
    expect(asal()).toHaveValue('')
    await waitFor(() => expect(lastListParams()).toMatchObject({ region_id: '10' }))
    expect(lastListParams()).not.toHaveProperty('origin_id')
  })

  it('sorts by Masuk, Shift and Kategori: ascending, descending, then back to the default, from page 1', async () => {
    renderPage(<TxPage config={RECEIPTS} />)
    await screen.findByText('B 9204 PJA')
    const head = (name) => screen.getByRole('columnheader', { name: new RegExp('^' + name + '$') })
    // The table is replaced by "Memuat..." while a new list loads.
    const clickHead = async (name) => fireEvent.click(within(await screen.findByRole('columnheader', { name: new RegExp('^' + name + '$') })).getByRole('button'))
    expect(lastListParams()).not.toHaveProperty('sort')
    expect(head('Shift')).toHaveAttribute('aria-sort', 'none')

    await clickHead('Shift')
    await waitFor(() => expect(lastListParams()).toMatchObject({ sort: 'shift', dir: 'asc', page: 1 }))
    expect(head('Shift')).toHaveAttribute('aria-sort', 'ascending')

    await clickHead('Shift')
    await waitFor(() => expect(lastListParams()).toMatchObject({ sort: 'shift', dir: 'desc' }))
    expect(head('Shift')).toHaveAttribute('aria-sort', 'descending')

    await clickHead('Kategori')
    await waitFor(() => expect(lastListParams()).toMatchObject({ sort: 'category', dir: 'asc' }))
    expect(head('Shift')).toHaveAttribute('aria-sort', 'none')

    await clickHead('Kategori')
    await clickHead('Kategori')
    await waitFor(() => expect(lastListParams()).not.toHaveProperty('sort'))
    expect(lastListParams()).not.toHaveProperty('dir')

    await clickHead('Masuk')
    await waitFor(() => expect(lastListParams()).toMatchObject({ sort: 'time_in', dir: 'asc' }))
    // The other columns are plain headers.
    expect(within(head('Plat')).queryByRole('button')).not.toBeInTheDocument()
  })

  it('production and delivery tabs ask for their own kind', async () => {
    const { unmount } = renderPage(<TxPage config={PRODUCTION} />)
    await waitFor(() => expect(lastListParams()).toMatchObject({ kind: 'production' }))
    unmount()
    renderPage(<TxPage config={DELIVERY} />)
    await waitFor(() => expect(lastListParams()).toMatchObject({ kind: 'delivery' }))
  })

  it('shows an empty state and a server error', async () => {
    listResponse = list([])
    renderPage(<TxPage config={RECEIPTS} />)
    expect(await screen.findByText('Belum ada transaksi untuk filter ini.')).toBeInTheDocument()
  })

  it('shows the error when the list cannot be loaded', async () => {
    store.get.mockImplementation((url) => (masters[url] ? Promise.resolve({ data: masters[url] }) : Promise.reject({ response: { data: { error: 'gagal' } } })))
    renderPage(<TxPage config={RECEIPTS} />)
    expect(await screen.findByRole('alert')).toHaveTextContent('gagal')
  })

  it('exports with the filters on screen, without paging, and shows a failed export', async () => {
    dl.downloadExport.mockResolvedValue()
    renderPage(<TxPage config={RECEIPTS} />)
    await screen.findByText('B 9204 PJA')
    fireEvent.change(screen.getByLabelText('Dari tanggal'), { target: { value: '2026-11-10' } })
    fireEvent.change(screen.getByLabelText('Shift'), { target: { value: '2' } })
    fireEvent.click(screen.getByRole('button', { name: 'Ekspor Excel' }))
    await waitFor(() => expect(dl.downloadExport).toHaveBeenCalledWith('/receipts/export', { date_from: '2026-11-10', shift: '2' }, 'penerimaan.xlsx'))

    dl.downloadExport.mockRejectedValue({ response: { data: { error: 'ekspor gagal' } } })
    fireEvent.click(screen.getByRole('button', { name: 'Ekspor Excel' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('ekspor gagal')
  })

  it('the delivery export keeps its kind', async () => {
    dl.downloadExport.mockResolvedValue()
    renderPage(<TxPage config={DELIVERY} />)
    await waitFor(() => expect(lastListParams()).toMatchObject({ kind: 'delivery' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Ekspor Excel' }))
    await waitFor(() => expect(dl.downloadExport).toHaveBeenCalledWith('/outputs/export', { kind: 'delivery' }, 'pengiriman.xlsx'))
  })

  it('pages through results', async () => {
    listResponse = list([receiptRow()], { total: 120 })
    renderPage(<TxPage config={RECEIPTS} />)
    await screen.findByText('B 9204 PJA')
    fireEvent.click(screen.getByRole('button', { name: 'Berikutnya' }))
    await waitFor(() => expect(lastListParams().page).toBe(2))
  })
})

describe('entering a receipt', () => {
  // Scoped to the form: the filter bar has fields with the same names (Kategori, Wilayah...).
  const fill = (scope, label, value) => fireEvent.change(within(scope).getByLabelText(label), { target: { value } })
  async function openForm() {
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    await screen.findByText('B 9204 PJA')
    fireEvent.click(screen.getByRole('button', { name: 'Tambah transaksi' }))
    return screen.findByRole('form', { name: 'Tambah transaksi' })
  }

  it('previews the derived values and sends the Jakarta-time body to the API', async () => {
    const form = await openForm()
    pick(form, 'Kategori', 'Fresh Waste')
    fill(form, 'Plat kendaraan', 'b 9565 por.')
    fill(form, 'Jam masuk', '2026-11-12T14:20')
    fill(form, 'Jam keluar', '2026-11-12T14:48')
    fill(form, 'Berat masuk (kg)', '12480')
    fill(form, 'Berat keluar (kg)', '5230')

    const derived = within(form).getByLabelText('Dihitung otomatis')
    expect(derived).toHaveTextContent('Netto: 7.250 kg')
    expect(derived).toHaveTextContent('Durasi: 28 menit')
    expect(derived).toHaveTextContent('Shift: 1')
    expect(derived).toHaveTextContent('Tanggal: 12/11/2026')

    fireEvent.click(within(form).getByRole('button', { name: 'Simpan' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledTimes(1))
    const [url, body] = store.post.mock.calls[0]
    expect(url).toBe('/receipts/')
    expect(body).toMatchObject({
      category_id: 1, plate_no: 'b 9565 por.', time_in: '2026-11-12T14:20:00+07:00', time_out: '2026-11-12T14:48:00+07:00',
      weight_in_kg: 12480, weight_out_kg: 5230, region_id: null, origin_id: null, vehicle_type_id: null,
    })
    // Derived values are never sent.
    expect(body).not.toHaveProperty('net_kg')
    expect(body).not.toHaveProperty('shift')
  })

  it('fills in the region when an origin is chosen, and narrows the origins to a region', async () => {
    const form = await openForm()
    pick(form, 'Wilayah', 'JAKARTA TIMUR')
    const origins = optionsOf(form, 'Asal / Kecamatan')
    expect(origins).toContain('CAKUNG')
    expect(origins).toContain('TPS 3R Cakung') // an origin without a region stays available
    expect(origins).not.toContain('CENGKARENG')
    pick(form, 'Asal / Kecamatan', 'CAKUNG')
    expect(within(form).getByLabelText('Wilayah')).toHaveValue('JAKARTA TIMUR')
  })

  it('warns and blocks saving when exit is before entry or an empty weight is larger', async () => {
    const form = await openForm()
    fill(form, 'Jam masuk', '2026-11-12T14:20')
    fill(form, 'Jam keluar', '2026-11-12T13:00')
    expect(within(form).getByText('Jam keluar tidak boleh sebelum jam masuk.')).toBeInTheDocument()
    expect(within(form).getByRole('button', { name: 'Simpan' })).toBeDisabled()
    fill(form, 'Jam keluar', '2026-11-12T15:00')
    fill(form, 'Berat masuk (kg)', '3000')
    fill(form, 'Berat keluar (kg)', '9000')
    expect(within(form).getByText(/Berat keluar tidak boleh lebih besar/)).toBeInTheDocument()
  })

  it('marks the field the server complained about', async () => {
    store.post.mockRejectedValueOnce({ response: { status: 422, data: { error: 'plat kendaraan wajib diisi', field: 'plate_no' } } })
    const form = await openForm()
    pick(form, 'Kategori', 'Fresh Waste')
    fill(form, 'Plat kendaraan', 'x')
    fill(form, 'Jam masuk', '2026-11-12T14:20')
    fill(form, 'Jam keluar', '2026-11-12T14:48')
    fill(form, 'Berat masuk (kg)', '9000')
    fill(form, 'Berat keluar (kg)', '3000')
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan' }))
    // Shown once, next to the field, not repeated under the form.
    expect(await within(form).findAllByText('plat kendaraan wajib diisi')).toHaveLength(1)
    expect(within(form).getByLabelText('Plat kendaraan')).toHaveAttribute('aria-invalid', 'true')
    // The message belongs to the value that was refused: editing the field clears it.
    fill(form, 'Plat kendaraan', 'B 1 X')
    expect(within(form).queryByText('plat kendaraan wajib diisi')).not.toBeInTheDocument()
  })

  it('narrows a long list while typing and picks with the keyboard', async () => {
    const form = await openForm()
    const box = within(form).getByLabelText('Asal / Kecamatan')
    fireEvent.focus(box)
    fireEvent.change(box, { target: { value: 'cak' } })
    expect(within(form).getAllByRole('option').map((o) => o.textContent)).toEqual(['CAKUNG', 'TPS 3R Cakung'])
    fireEvent.change(box, { target: { value: 'cakung' } })
    fireEvent.change(box, { target: { value: 'zzz' } })
    expect(within(form).getByText('Tidak ada yang cocok')).toBeInTheDocument()
    fireEvent.change(box, { target: { value: 'cakung' } })
    fireEvent.keyDown(box, { key: 'Enter' })
    expect(box).toHaveValue('CAKUNG')
    expect(within(form).getByLabelText('Wilayah')).toHaveValue('JAKARTA TIMUR')
  })

  it('keeps entry time from passing exit time and the other way round', async () => {
    const form = await openForm()
    fill(form, 'Jam masuk', '2026-11-12T14:20')
    fill(form, 'Jam keluar', '2026-11-12T15:00')
    expect(within(form).getByLabelText('Jam masuk')).toHaveAttribute('max', '2026-11-12T15:00')
    expect(within(form).getByLabelText('Jam keluar')).toHaveAttribute('min', '2026-11-12T14:20')
  })

  it('names an empty required field in Indonesian instead of the browser tooltip, and sends nothing', async () => {
    const form = await openForm()
    expect(form).toHaveAttribute('novalidate')
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan' }))
    expect(within(form).getByText('Kategori wajib diisi')).toBeInTheDocument()
    expect(within(form).getByText('Plat kendaraan wajib diisi')).toBeInTheDocument()
    expect(store.post).not.toHaveBeenCalled()
    pick(form, 'Kategori', 'Fresh Waste')
    expect(within(form).queryByText('Kategori wajib diisi')).not.toBeInTheDocument()
  })

  it('shows the 255-character limit on the note', async () => {
    const form = await openForm()
    expect(within(form).getByLabelText('Keterangan (maks. 255 karakter)')).toHaveAttribute('maxlength', '255')
  })
})

describe('delivery form', () => {
  it('offers only offtakers as destination, and the delivery-only fields', async () => {
    listResponse = list([])
    renderPage(<TxPage config={DELIVERY} />)
    await screen.findByText('Belum ada transaksi untuk filter ini.')
    fireEvent.click(screen.getByRole('button', { name: 'Tambah transaksi' }))
    const form = await screen.findByRole('form', { name: 'Tambah transaksi' })
    const options = optionsOf(form, 'Offtaker')
    expect(options).toContain('PT. INDOCEMENT TUNGGAL PRAKARSA')
    expect(options).not.toContain('GUDANG BARU')
    expect(within(form).getByLabelText('No. struk')).toBeInTheDocument()
    expect(within(form).getByLabelText('Nama ekspenditur')).toBeInTheDocument()
  })

  it('production form offers storage destinations, not offtakers', async () => {
    listResponse = list([])
    renderPage(<TxPage config={PRODUCTION} />)
    await screen.findByText('Belum ada transaksi untuk filter ini.')
    fireEvent.click(screen.getByRole('button', { name: 'Tambah transaksi' }))
    const form = await screen.findByRole('form', { name: 'Tambah transaksi' })
    const options = optionsOf(form, 'Lokasi tujuan')
    expect(options).toContain('GUDANG BARU')
    expect(options).not.toContain('PT. INDOCEMENT TUNGGAL PRAKARSA')
  })
})

describe('row actions follow the edit window', () => {
  // Two days ago: inside Anggota's request window (H+1 to H+5).
  const daysAgo = (n) => new Date(Date.parse(`${today}T12:00:00Z`) - n * 86400000).toISOString().slice(0, 10)
  const oldDay = daysAgo(2)
  const old = receiptRow({ id: 2, tx_date: oldDay, plate_no: 'B 0001 OLD', time_in: `${oldDay}T09:00:00+07:00`, time_out: `${oldDay}T09:30:00+07:00` })

  it('Admin Timbangan can change today\'s row but must request a change to an older one', async () => {
    listResponse = list([receiptRow(), old])
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    const todayRow = (await screen.findByText('B 9204 PJA')).closest('tr')
    expect(within(todayRow).getByRole('button', { name: 'Ubah' })).toBeInTheDocument()
    expect(within(todayRow).getByRole('button', { name: 'Hapus' })).toBeInTheDocument()
    const oldRow = screen.getByText('B 0001 OLD').closest('tr')
    expect(within(oldRow).queryByRole('button', { name: 'Ubah' })).not.toBeInTheDocument()
    expect(within(oldRow).getByRole('button', { name: 'Ajukan permohonan' })).toBeEnabled()
  })

  it('opens the change history of a row and hides the button past H+5', async () => {
    const day = daysAgo(6)
    listResponse = list([receiptRow(), receiptRow({ id: 3, tx_date: day, plate_no: 'B 0006 OLD', time_in: `${day}T09:00:00+07:00`, time_out: `${day}T09:30:00+07:00` })])
    const history = { items: [{ id: 9, action: 'update', occurred_at: `${today}T10:00:00+07:00`, full_name: 'Budi', old_values: { plate_no: 'B 1 A' }, new_values: { plate_no: 'B 2 B' } }] }
    store.get.mockImplementation((url) => Promise.resolve({ data: url === '/edit-requests/' ? myRequests : url === '/receipts/1/history' ? history : masters[url] ?? listResponse }))
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    const todayRow = (await screen.findByText('B 9204 PJA')).closest('tr')
    fireEvent.click(within(todayRow).getByRole('button', { name: 'Riwayat' }))
    const panel = await screen.findByRole('region', { name: 'Riwayat perubahan' })
    expect(await within(panel).findByText('B 2 B')).toBeInTheDocument()
    expect(within(panel).getByText(/Budi/)).toBeInTheDocument()
    const oldRow = screen.getByText('B 0006 OLD').closest('tr')
    expect(within(oldRow).queryByRole('button', { name: 'Riwayat' })).not.toBeInTheDocument()
  })

  it('scrolls to the entry form and the history panel when they open', async () => {
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    renderPage(<TxPage config={RECEIPTS} />, 'plant_manager')
    const row = (await screen.findByText('B 9204 PJA')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Ubah' }))
    await screen.findByRole('form', { name: 'Ubah transaksi' })
    expect(scroll).toHaveBeenCalledTimes(1)
    fireEvent.click(within(screen.getByRole('form', { name: 'Ubah transaksi' })).getByRole('button', { name: 'Batal' }))
    fireEvent.click(within(row).getByRole('button', { name: 'Riwayat' }))
    await screen.findByRole('region', { name: 'Riwayat perubahan' })
    expect(scroll).toHaveBeenCalledTimes(2)
    delete Element.prototype.scrollIntoView
  })

  it('labels a status-only change "Verifikasi" and a data change "Ubah"', async () => {
    const mk = (id, newV) => ({ id, action: 'update', occurred_at: `${today}T10:00:00+07:00`, full_name: 'Budi', old_values: {}, new_values: newV })
    const history = { items: [mk(1, { verification_status: 'benar' }), mk(2, { weight_in_kg: 1, verification_status: 'belum_diverifikasi' })] }
    store.get.mockImplementation((url) => Promise.resolve({ data: url === '/edit-requests/' ? myRequests : url === '/receipts/1/history' ? history : masters[url] ?? listResponse }))
    renderPage(<TxPage config={RECEIPTS} />, 'plant_manager')
    fireEvent.click(within((await screen.findByText('B 9204 PJA')).closest('tr')).getByRole('button', { name: 'Riwayat' }))
    const panel = await screen.findByRole('region', { name: 'Riwayat perubahan' })
    expect(await within(panel).findByText('Verifikasi')).toBeInTheDocument()
    expect(within(panel).getByText('Ubah')).toBeInTheDocument()
  })

  it('scrolls to the request dialog once when it opens, not on every keystroke', async () => {
    const scroll = vi.fn()
    Element.prototype.scrollIntoView = scroll
    listResponse = list([old])
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    fireEvent.click(within((await screen.findByText('B 0001 OLD')).closest('tr')).getByRole('button', { name: 'Ajukan permohonan' }))
    const form = await screen.findByRole('form', { name: 'Permohonan edit' })
    expect(scroll).toHaveBeenCalledTimes(1)
    fireEvent.change(within(form).getByLabelText('Alasan'), { target: { value: 'a' } })
    fireEvent.change(within(form).getByLabelText('Alasan'), { target: { value: 'ab' } })
    expect(scroll).toHaveBeenCalledTimes(1)
    delete Element.prototype.scrollIntoView
  })

  it('starts the request dialog on the action that is still free', async () => {
    myRequests = [{ id: 7, kind: 'receipt', tx_id: 2, action: 'edit', status: 'menunggu_spv' }]
    listResponse = list([old])
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    fireEvent.click(within((await screen.findByText('B 0001 OLD')).closest('tr')).getByRole('button', { name: 'Ajukan permohonan' }))
    const form = await screen.findByRole('form', { name: 'Permohonan edit' })
    expect(within(form).getByLabelText('Yang diajukan')).toHaveValue('delete')
  })

  it('asks for a reason in Indonesian before sending a request', async () => {
    listResponse = list([old])
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    fireEvent.click(within((await screen.findByText('B 0001 OLD')).closest('tr')).getByRole('button', { name: 'Ajukan permohonan' }))
    const form = await screen.findByRole('form', { name: 'Permohonan edit' })
    fireEvent.click(within(form).getByRole('button', { name: 'Kirim permohonan' }))
    expect(within(form).getByText('Alasan wajib diisi')).toBeInTheDocument()
    expect(store.post).not.toHaveBeenCalled()
  })

  it('Admin Timbangan sees no request button once the row is past H+5', async () => {
    const day = daysAgo(6)
    listResponse = list([receiptRow({ id: 3, tx_date: day, plate_no: 'B 0006 OLD', time_in: `${day}T09:00:00+07:00`, time_out: `${day}T09:30:00+07:00` })])
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    const row = (await screen.findByText('B 0006 OLD')).closest('tr')
    expect(within(row).queryByRole('button', { name: 'Ajukan permohonan' })).not.toBeInTheDocument()
    expect(within(row).getByText('Lewat H+5')).toBeInTheDocument()
  })

  const req = (over) => ({ id: 7, kind: 'receipt', tx_id: 2, action: 'edit', status: 'menunggu_spv', expires_at: null, ...over })

  it('files a request with a reason through the dialog', async () => {
    listResponse = list([old])
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    const row = (await screen.findByText('B 0001 OLD')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Ajukan permohonan' }))
    const form = await screen.findByRole('form', { name: 'Permohonan edit' })
    fireEvent.change(within(form).getByLabelText('Yang diajukan'), { target: { value: 'delete' } })
    fireEvent.change(within(form).getByLabelText('Alasan'), { target: { value: 'input ganda' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Kirim permohonan' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/edit-requests/', { kind: 'receipt', tx_id: 2, action: 'delete', reason: 'input ganda' }))
    await waitFor(() => expect(screen.queryByRole('form', { name: 'Permohonan edit' })).not.toBeInTheDocument())
  })

  it('shows the server message when a request is refused', async () => {
    listResponse = list([old])
    store.post.mockRejectedValue({ response: { data: { error: 'sudah ada permohonan yang masih berjalan' } } })
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    fireEvent.click(within((await screen.findByText('B 0001 OLD')).closest('tr')).getByRole('button', { name: 'Ajukan permohonan' }))
    const form = await screen.findByRole('form', { name: 'Permohonan edit' })
    fireEvent.change(within(form).getByLabelText('Alasan'), { target: { value: 'x' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Kirim permohonan' }))
    expect(await within(form).findByRole('alert')).toHaveTextContent('sudah ada permohonan yang masih berjalan')
  })

  it('a pending request shows who it waits for, and its action cannot be requested twice', async () => {
    listResponse = list([old])
    myRequests = [req({ status: 'menunggu_pengawas' })]
    renderPage(<TxPage config={RECEIPTS} />, 'plant_head')
    const row = (await screen.findByText('B 0001 OLD')).closest('tr')
    expect(await within(row).findByText('Menunggu Pengawas: ubah')).toBeInTheDocument()
    fireEvent.click(within(row).getByRole('button', { name: 'Ajukan permohonan' }))
    const form = await screen.findByRole('form', { name: 'Permohonan edit' })
    expect(within(within(form).getByLabelText('Yang diajukan')).getByRole('option', { name: 'Mengubah data' })).toBeDisabled()
  })

  it('an approved request opens the edit button, and editing sends PUT', async () => {
    listResponse = list([old])
    myRequests = [req({ status: 'disetujui', expires_at: '2026-11-13T18:00:00+07:00' })]
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    const row = (await screen.findByText('B 0001 OLD')).closest('tr')
    const edit = await within(row).findByRole('button', { name: 'Ubah (izin disetujui)' })
    expect(within(row).queryByRole('button', { name: /Hapus/ })).not.toBeInTheDocument()
    fireEvent.click(edit)
    const form = await screen.findByRole('form', { name: /Ubah transaksi/ })
    fireEvent.submit(form)
    await waitFor(() => expect(store.put).toHaveBeenCalledWith('/receipts/2', expect.any(Object)))
  })

  it('requests of another kind or an expired one do not open anything', async () => {
    listResponse = list([old])
    myRequests = [req({ kind: 'output', status: 'disetujui' }), req({ id: 8, status: 'kedaluwarsa' })]
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    const row = (await screen.findByText('B 0001 OLD')).closest('tr')
    expect(within(row).queryByRole('button', { name: /izin disetujui/ })).not.toBeInTheDocument()
    expect(within(row).getByRole('button', { name: 'Ajukan permohonan' })).toBeInTheDocument()
  })

  it('Plant Manager never sees request buttons or asks for requests', async () => {
    listResponse = list([old])
    renderPage(<TxPage config={RECEIPTS} />, 'plant_manager')
    await screen.findByText('B 0001 OLD')
    expect(screen.queryByRole('button', { name: 'Ajukan permohonan' })).not.toBeInTheDocument()
    expect(store.get.mock.calls.some(([u]) => u === '/edit-requests/')).toBe(false)
  })

  it('Plant Manager can change any row', async () => {
    listResponse = list([old])
    renderPage(<TxPage config={RECEIPTS} />, 'plant_manager')
    const row = (await screen.findByText('B 0001 OLD')).closest('tr')
    expect(within(row).getByRole('button', { name: 'Ubah' })).toBeInTheDocument()
  })

  it('only supervisors get the verification select', async () => {
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    await screen.findByText('B 9204 PJA')
    expect(screen.queryByLabelText('Verifikasi B 9204 PJA')).not.toBeInTheDocument()
  })

  it('a supervisor changes verification through PATCH', async () => {
    renderPage(<TxPage config={RECEIPTS} />, 'plant_head')
    await screen.findByText('B 9204 PJA')
    fireEvent.change(screen.getByLabelText('Verifikasi B 9204 PJA'), { target: { value: 'benar' } })
    await waitFor(() => expect(store.patch).toHaveBeenCalledWith('/receipts/1/verification', { status: 'benar' }))
  })

  it('editing a row sends PUT with the row id', async () => {
    renderPage(<TxPage config={RECEIPTS} />, 'plant_manager')
    const row = (await screen.findByText('B 9204 PJA')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Ubah' }))
    const form = await screen.findByRole('form', { name: 'Ubah transaksi' })
    expect(within(form).getByLabelText('Plat kendaraan')).toHaveValue('B 9204 PJA')
    expect(within(form).getByLabelText('Jam masuk')).toHaveValue(`${today}T14:20`)
    fireEvent.change(within(form).getByLabelText('Plat kendaraan'), { target: { value: 'B 1 A' } })
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan perubahan' }))
    await waitFor(() => expect(store.put).toHaveBeenCalledWith('/receipts/1', expect.objectContaining({ plate_no: 'B 1 A' })))
  })

  it('keeps the seconds of a time that was not touched, and sends a changed time without them', async () => {
    listResponse = list([receiptRow({ time_in: `${today}T14:20:37+07:00`, time_out: `${today}T14:48:12+07:00` })])
    renderPage(<TxPage config={RECEIPTS} />, 'plant_manager')
    const row = (await screen.findByText('B 9204 PJA')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Ubah' }))
    const form = await screen.findByRole('form', { name: 'Ubah transaksi' })
    fireEvent.change(within(form).getByLabelText('Jam keluar'), { target: { value: `${today}T15:00` } })
    fireEvent.click(within(form).getByRole('button', { name: 'Simpan perubahan' }))
    await waitFor(() => expect(store.put).toHaveBeenCalledWith('/receipts/1', expect.objectContaining({
      time_in: `${today}T14:20:37+07:00`, // untouched: original seconds survive
      time_out: `${today}T15:00:00+07:00`, // edited: the new minute
    })))
  })

  it('deleting asks for confirmation first', async () => {
    const confirm = vi.spyOn(window, 'confirm')
    confirm.mockReturnValueOnce(false)
    renderPage(<TxPage config={RECEIPTS} />, 'plant_manager')
    const row = (await screen.findByText('B 9204 PJA')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Hapus' }))
    expect(store.delete).not.toHaveBeenCalled()
    confirm.mockReturnValueOnce(true)
    fireEvent.click(within(row).getByRole('button', { name: 'Hapus' }))
    await waitFor(() => expect(store.delete).toHaveBeenCalledWith('/receipts/1'))
    confirm.mockRestore()
  })
})

describe('import shortcut', () => {
  it('supervisors get a link to the import page for the right kind; Admin Timbangan does not', async () => {
    renderPage(<TxPage config={DELIVERY} />, 'plant_head')
    await screen.findByText('B 9204 PJA')
    expect(screen.getByRole('link', { name: 'Impor Excel' })).toHaveAttribute('href', '/pengaturan/impor?kind=outputs')
  })

  it('is hidden from Admin Timbangan, who may not import', async () => {
    renderPage(<TxPage config={RECEIPTS} />, 'weighing_admin')
    await screen.findByText('B 9204 PJA')
    expect(screen.queryByRole('link', { name: 'Impor Excel' })).not.toBeInTheDocument()
  })
})

describe('combined Timbangan view', () => {
  const item = (over) => ({ kind: 'receipt', id: 1, tx_date: today, shift: 1, time_in: `${today}T09:00:00+07:00`, time_out: `${today}T09:30:00+07:00`, category: 'Fresh Waste', plate_no: 'B 1 A', place: 'CENGKARENG', weight_in_kg: 9000, weight_out_kg: 3000, net_kg: 6000, operator_in: 'Budi', verification_status: 'benar', ...over })

  it('lists every kind read-only and filters by tab', async () => {
    listResponse = list([item({}), item({ kind: 'delivery', id: 2, plate_no: 'B 2 B', place: 'PT. INDOCEMENT TUNGGAL PRAKARSA' })])
    renderPage(<Weighings />, 'weighing_admin')
    expect(await screen.findByText('B 2 B')).toBeInTheDocument()
    expect(screen.getByText('Pengiriman', { selector: 'td' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Ubah' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Tambah transaksi' })).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('tab', { name: 'Produksi' }))
    await waitFor(() => expect(lastListParams()).toMatchObject({ kind: 'production', page: 1 }))
  })
})
