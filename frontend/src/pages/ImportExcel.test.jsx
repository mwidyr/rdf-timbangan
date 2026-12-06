import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router-dom'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const store = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../api.js', () => ({
  api: store,
  errorMessage: (err) => err?.response?.data?.error || 'error',
  errorField: () => undefined,
}))

import ImportExcel from './ImportExcel.jsx'

const masters = {
  '/master/receipt-categories/': [{ id: 1, name: 'Fresh Waste' }],
  '/master/output-categories/': [{ id: 40, name: 'RDF MSW' }],
  '/master/vehicle-types/': [],
  '/master/regions/': [],
  '/master/origins/': [{ id: 31, name: 'TAMAN SARI' }, { id: 32, name: 'CAKUNG' }],
  '/master/locations/': [],
  '/master/drivers/': [],
  '/master/production-lines/': [],
}

const batch = { id: 7, kind: 'receipts', filename: 'penerimaan.xlsx', status: 'preview', total_rows: 5, imported_rows: 0, skipped_rows: 0, created_by_name: 'Admin' }
const response = (over = {}) => ({
  batch,
  summary: { total: 5, ok: 3, problem: 1, duplicate: 1, warnings: 1 },
  unknown: [],
  problems: [],
  problems_truncated: false,
  sample: [{ row_no: 12, date: '2026-11-12', time_in: '14:20', plate_no: 'B 9204 PJA', category: 'Fresh Waste', place: 'CENGKARENG', net_kg: 7250 }],
  ...over,
})

function renderPage(initial = '/pengaturan/impor') {
  return render(
    <MemoryRouter initialEntries={[initial]}>
      <ImportExcel />
    </MemoryRouter>,
  )
}

const pickFile = (name = 'penerimaan.xlsx') => {
  const file = new File(['x'], name, { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' })
  fireEvent.change(screen.getByLabelText('File Excel', { exact: false }), { target: { files: [file] } })
  return file
}

beforeEach(() => {
  vi.clearAllMocks()
  store.get.mockImplementation((url) => Promise.resolve({ data: url === '/imports/' ? [] : masters[url] ?? [] }))
  store.post.mockResolvedValue({ data: response() })
})

describe('Import Excel page', () => {
  it('previews an uploaded file and shows the counts, without importing yet', async () => {
    renderPage()
    const file = pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    const summary = await screen.findByLabelText('Ringkasan')
    expect(within(summary).getByText('Total baris').parentElement).toHaveTextContent('5')
    expect(within(summary).getByText('Siap diimpor').parentElement).toHaveTextContent('3')
    expect(within(summary).getByText('Bermasalah').parentElement).toHaveTextContent('1')

    const [url, body] = store.post.mock.calls[0]
    expect(url).toBe('/imports/')
    expect(body.get('kind')).toBe('receipts')
    expect(body.get('file')).toBe(file)
    expect(store.post).toHaveBeenCalledTimes(1) // nothing confirmed
    expect(screen.getByRole('button', { name: 'Impor 3 baris' })).toBeEnabled()
    expect(within(screen.getByLabelText('Contoh baris')).getByText('B 9204 PJA')).toBeInTheDocument()
  })

  it('preselects the kind from the link used on the transaction tabs', () => {
    renderPage('/pengaturan/impor?kind=outputs')
    expect(screen.getByLabelText('Jenis data')).toHaveValue('outputs')
    expect(screen.getByText(/sheet "Hasil Produksi & Pengiriman"/)).toBeInTheDocument()
  })

  it('shows the upload error from the server', async () => {
    store.post.mockRejectedValueOnce({ response: { data: { error: 'sheet tidak ditemukan: "Penerimaan"' } } })
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('sheet tidak ditemukan')
    expect(screen.queryByLabelText('Ringkasan')).not.toBeInTheDocument()
  })

  it('needs a file before it can check', () => {
    renderPage()
    expect(screen.getByRole('button', { name: 'Periksa file' })).toBeDisabled()
  })

  it('lists problems with row and column, and downloads the CSV report', async () => {
    const problems = [
      { row_no: 14, status: 'problem', problems: [{ field: 'weight_out_kg', column: 'Berat Keluar', message: 'berat keluar tidak boleh lebih besar' }] },
      { row_no: 15, status: 'ok', problems: [{ field: 'net_kg', column: 'Netto', message: 'Netto di file berbeda', warning: true }] },
    ]
    store.post.mockResolvedValueOnce({ data: response({ problems }) })
    URL.createObjectURL = vi.fn(() => 'blob:x')
    URL.revokeObjectURL = vi.fn()
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {}) // jsdom cannot navigate to a download
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    const list = await screen.findByLabelText('Masalah')
    expect(within(list).getByText('Berat Keluar')).toBeInTheDocument()
    expect(within(list).getByText('Peringatan')).toBeInTheDocument()

    store.post.mockResolvedValueOnce({ data: 'Baris,Status\n14,problem' })
    fireEvent.click(within(list).getByRole('button', { name: 'Unduh laporan (CSV)' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/imports/7/problems', { mapping: {} }, { responseType: 'text' }))
    expect(URL.createObjectURL).toHaveBeenCalled()
  })

  it('maps an unknown value, rechecks with the mapping, and confirms with it', async () => {
    const unknown = [{ field: 'origin', key: 'tamansarii', value: 'Taman Sarii', count: 2 }]
    store.post.mockResolvedValueOnce({ data: response({ unknown, summary: { total: 5, ok: 1, problem: 3, duplicate: 1, warnings: 0 } }) })
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    const table = await screen.findByLabelText('Nilai tidak dikenal')
    expect(within(table).getByText('Taman Sarii')).toBeInTheDocument()
    expect(within(table).getByText('Kecamatan')).toBeInTheDocument()

    store.post.mockResolvedValueOnce({ data: response({ unknown: [], summary: { total: 5, ok: 3, problem: 1, duplicate: 1, warnings: 0 } }) })
    fireEvent.change(within(table).getByLabelText('Padanan untuk Taman Sarii'), { target: { value: '31' } })
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/imports/7/evaluate', { mapping: { origin: { tamansarii: 31 } } }))
    expect(await screen.findByRole('button', { name: 'Impor 3 baris' })).toBeEnabled()
    expect(screen.queryByLabelText('Nilai tidak dikenal')).not.toBeInTheDocument()

    store.post.mockResolvedValueOnce({ data: response({ batch: { ...batch, status: 'imported', imported_rows: 3, skipped_rows: 2 } }) })
    fireEvent.click(screen.getByRole('button', { name: 'Impor 3 baris' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/imports/7/confirm', { mapping: { origin: { tamansarii: 31 } } }))
    expect(await screen.findByRole('status')).toHaveTextContent('3 baris diimpor, 2 dilewati')
    expect(screen.queryByLabelText('Ringkasan')).not.toBeInTheDocument()
  })

  it('lets an optional unknown value be left empty, but not a required one', async () => {
    const unknown = [
      { field: 'origin', key: 'x', value: 'Asal X', count: 1 },
      { field: 'category', key: 'y', value: 'Jenis Y', count: 1 },
    ]
    store.post.mockResolvedValueOnce({ data: response({ unknown }) })
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    await screen.findByLabelText('Nilai tidak dikenal')
    const optional = within(screen.getByLabelText('Padanan untuk Asal X')).getAllByRole('option').map((o) => o.textContent)
    const requiredOpts = within(screen.getByLabelText('Padanan untuk Jenis Y')).getAllByRole('option').map((o) => o.textContent)
    expect(optional).toContain('(kosongkan kolom ini)')
    expect(requiredOpts).not.toContain('(kosongkan kolom ini)')
    store.post.mockResolvedValueOnce({ data: response({ unknown }) })
    fireEvent.change(screen.getByLabelText('Padanan untuk Asal X'), { target: { value: '__empty' } })
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/imports/7/evaluate', { mapping: { origin: { x: null } } }))
  })

  it('cannot import when nothing is valid, and says why', async () => {
    const problems = [{ row_no: 12, status: 'problem', problems: [{ field: 'time_out', column: 'Keluar', message: 'Jam keluar (07:00) lebih awal dari jam masuk (09:00)' }] }]
    store.post.mockResolvedValueOnce({ data: response({ summary: { total: 3, ok: 0, problem: 1, duplicate: 2, warnings: 0 }, problems }) })
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    expect(await screen.findByRole('button', { name: 'Impor 0 baris' })).toBeDisabled()
    expect(screen.getByText('Tidak ada baris yang bisa diimpor.')).toBeInTheDocument()
    expect(screen.getAllByText('Jam keluar (07:00) lebih awal dari jam masuk (09:00)').length).toBeGreaterThan(1)
  })

  it('asks for confirmation when a file with the same name was imported before, and shows how many rows it brought in', async () => {
    const previous_imports = [{ id: 4, filename: 'penerimaan.xlsx', imported_rows: 11, skipped_rows: 1, confirmed_at: '2026-11-22T16:36:00+07:00', same_content: true }]
    store.post.mockResolvedValueOnce({ data: response({ previous_imports }) })
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    expect(await screen.findByText(/pernah diimpor 1 kali, total 11 baris/)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Impor 3 baris' }))
    expect(store.post).not.toHaveBeenCalledWith('/imports/7/confirm', expect.anything())
    store.post.mockResolvedValueOnce({ data: response({ batch: { ...batch, status: 'imported', imported_rows: 3, skipped_rows: 2 } }) })
    fireEvent.click(screen.getByRole('button', { name: 'Ya, lanjutkan impor' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/imports/7/confirm', { mapping: {} }))
  })

  it('warns that BLACKLIST rows are not imported and offers no BLACKLIST match', async () => {
    const unknown = [{ field: 'origin', key: 'x', value: 'Asal X', count: 1 }]
    store.get.mockImplementation((url) => Promise.resolve({ data: url === '/imports/' ? [] : url === '/master/origins/' ? [{ id: 1, name: 'CAKUNG' }, { id: 2, name: 'BLACKLIST', kind: 'blacklist' }] : masters[url] ?? [] }))
    store.post.mockResolvedValueOnce({ data: response({ unknown, summary: { total: 5, ok: 3, problem: 2, duplicate: 0, warnings: 0, blacklist: 2 } }) })
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    expect(await screen.findByText('2 baris dengan asal BLACKLIST tidak akan diimpor.')).toBeInTheDocument()
    const opts = within(screen.getByLabelText('Padanan untuk Asal X')).getAllByRole('option').map((o) => o.textContent)
    expect(opts).toContain('CAKUNG')
    expect(opts).not.toContain('BLACKLIST')
  })

  it('cancelling discards the preview', async () => {
    renderPage()
    pickFile()
    fireEvent.click(screen.getByRole('button', { name: 'Periksa file' }))
    await screen.findByLabelText('Ringkasan')
    store.post.mockResolvedValueOnce({ data: { status: 'cancelled' } })
    fireEvent.click(screen.getByRole('button', { name: 'Batal' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/imports/7/cancel'))
    expect(screen.queryByLabelText('Ringkasan')).not.toBeInTheDocument()
  })

  it('shows the import history', async () => {
    store.get.mockImplementation((url) =>
      Promise.resolve({ data: url === '/imports/' ? [{ id: 3, kind: 'receipts', filename: 'lama.xlsx', imported_rows: 120, skipped_rows: 4, created_by_name: 'Budi', created_at: '2026-11-12T14:20:00+07:00', confirmed_at: '2026-11-12T14:25:00+07:00' }] : masters[url] ?? [] }),
    )
    renderPage()
    expect(await screen.findByText('lama.xlsx')).toBeInTheDocument()
    expect(screen.getByText('120')).toBeInTheDocument()
    expect(screen.getByText('12/11/2026 14:25')).toBeInTheDocument()
  })
})
