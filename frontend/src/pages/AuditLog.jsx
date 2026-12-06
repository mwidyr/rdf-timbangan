import { Fragment, useCallback, useEffect, useMemo, useState } from 'react'
import { api, errorMessage } from '../api.js'
import Pagination from '../components/Pagination.jsx'
import { downloadExport } from '../download.js'
import { formatDateTime } from '../time.js'

const PAGE_SIZE = 50
export const ACTION_LABEL = {
  create: 'Tambah', update: 'Ubah', delete: 'Hapus', approve: 'Setujui', reject: 'Tolak', login: 'Login', export: 'Ekspor',
}
const ENTITY_LABEL = {
  receipts: 'Penerimaan', outputs: 'Produksi / Pengiriman', edit_requests: 'Permohonan edit', user: 'Pengguna', users: 'Pengguna',
  targets: 'Target', daily_notes: 'Catatan harian', quality_trends: 'Quality trend', imports: 'Impor Excel', audit_logs: 'Audit Log',
  import_batches: 'Impor Excel', stock_opening_balances: 'Saldo awal stok', tv_screens: 'Layar videotron',
  regions: 'Master: Wilayah', origins: 'Master: Asal / Kecamatan', 'receipt-categories': 'Master: Kategori penerimaan',
  'output-categories': 'Master: Kategori produksi', 'vehicle-types': 'Master: Tipe kendaraan', drivers: 'Master: Pengemudi',
  locations: 'Master: Lokasi & Tujuan', 'production-lines': 'Master: Line produksi',
  report_penerimaan: 'Laporan penerimaan', report_produksi: 'Laporan hasil produksi', report_pengiriman: 'Laporan pengiriman',
}
const entityLabel = (e) => ENTITY_LABEL[e] || e

const show = (v) => (v === null || v === undefined ? '-' : typeof v === 'object' ? JSON.stringify(v) : String(v))

// Old and new values side by side. Updates store only the columns that changed.
export function Diff({ row }) {
  const oldV = row.old_values || {}
  const newV = row.new_values || {}
  const keys = [...new Set([...Object.keys(oldV), ...Object.keys(newV)])]
  if (keys.length === 0) return <p className="muted">Tidak ada rincian nilai.</p>
  return (
    <table className="table diff" aria-label="Selisih nilai">
      <thead>
        <tr>
          <th>Kolom</th>
          <th>Nilai lama</th>
          <th>Nilai baru</th>
        </tr>
      </thead>
      <tbody>
        {keys.map((k) => (
          <tr key={k}>
            <td>{k}</td>
            <td>{show(oldV[k])}</td>
            <td>{show(newV[k])}</td>
          </tr>
        ))}
      </tbody>
    </table>
  )
}

const EMPTY = { date_from: '', date_to: '', user_id: '', action: '', entity: '', q: '' }

// Audit Log: every change, approval, login and export, newest first (docs/07-audit-and-export.md).
export default function AuditLog() {
  const [filters, setFilters] = useState(EMPTY)
  const [page, setPage] = useState(1)
  const [data, setData] = useState({ items: [], total: 0 })
  const [options, setOptions] = useState({ users: [], entities: [], actions: [] })
  const [open, setOpen] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [exporting, setExporting] = useState(false)

  const filterParams = useMemo(() => {
    const p = {}
    for (const [k, v] of Object.entries(filters)) if (v !== '') p[k] = v
    return p
  }, [filters])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await api.get('/audit-logs/', { params: { ...filterParams, page, page_size: PAGE_SIZE } })
      setData(r.data)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [filterParams, page])

  useEffect(() => {
    load()
  }, [load])

  useEffect(() => {
    api
      .get('/audit-logs/options')
      .then((r) => setOptions(r.data))
      .catch(() => {})
  }, [])

  const set = (name) => (e) => {
    setFilters({ ...filters, [name]: e.target.value })
    setPage(1)
    setOpen(null)
  }

  const exportFile = async () => {
    setExporting(true)
    try {
      await downloadExport('/audit-logs/export', filterParams, 'audit-log.xlsx')
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setExporting(false)
    }
  }

  return (
    <section className="page wide">
      <div className="page-head">
        <h1>Audit Log</h1>
        <button type="button" className="btn-secondary" onClick={exportFile} disabled={exporting}>
          {exporting ? 'Menyiapkan...' : 'Ekspor Excel'}
        </button>
      </div>
      <p className="muted">Catatan semua perubahan data, keputusan persetujuan, login, dan ekspor. Catatan tidak bisa diubah atau dihapus.</p>

      <div className="card filters" role="search" aria-label="Filter">
        <label>
          Dari tanggal
          <input type="date" value={filters.date_from} onChange={set('date_from')} aria-label="Dari tanggal" />
        </label>
        <label>
          Sampai tanggal
          <input type="date" value={filters.date_to} onChange={set('date_to')} aria-label="Sampai tanggal" />
        </label>
        <label>
          Pengguna
          <select value={filters.user_id} onChange={set('user_id')} aria-label="Pengguna">
            <option value="">Semua</option>
            {options.users.map((u) => (
              <option key={u.id} value={u.id}>
                {u.full_name} ({u.username})
              </option>
            ))}
          </select>
        </label>
        <label>
          Aksi
          <select value={filters.action} onChange={set('action')} aria-label="Aksi">
            <option value="">Semua</option>
            {options.actions.map((a) => (
              <option key={a} value={a}>
                {ACTION_LABEL[a] || a}
              </option>
            ))}
          </select>
        </label>
        <label>
          Entitas
          <select value={filters.entity} onChange={set('entity')} aria-label="Entitas">
            <option value="">Semua</option>
            {options.entities.map((en) => (
              <option key={en} value={en}>
                {entityLabel(en)}
              </option>
            ))}
          </select>
        </label>
        <label>
          Cari ID
          <input value={filters.q} onChange={set('q')} aria-label="Cari ID" />
        </label>
        <button type="button" className="btn-secondary" onClick={() => { setFilters(EMPTY); setPage(1); setOpen(null) }}>
          Atur ulang
        </button>
      </div>

      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <p className="summary" aria-live="polite">
        {data.total} catatan
      </p>

      <div className="table-wrap">
        <table className="table" aria-label="Daftar audit log">
          <thead>
            <tr>
              <th>Waktu</th>
              <th>Pengguna</th>
              <th>Aksi</th>
              <th>Entitas</th>
              <th>ID</th>
              <th>Alasan</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {loading && data.items.length === 0 && (
              <tr>
                <td colSpan={7} className="muted">
                  Memuat...
                </td>
              </tr>
            )}
            {!loading && data.items.length === 0 && (
              <tr>
                <td colSpan={7} className="muted">
                  Tidak ada catatan untuk filter ini.
                </td>
              </tr>
            )}
            {data.items.map((row) => (
              <Fragment key={row.id}>
                <tr>
                  <td>{formatDateTime(row.occurred_at)}</td>
                  <td>{row.username ? `${row.full_name} (${row.username})` : <span className="muted">(sistem)</span>}</td>
                  <td>{ACTION_LABEL[row.action] || row.action}</td>
                  <td>{entityLabel(row.entity)}</td>
                  <td>{row.entity_id || '-'}</td>
                  <td>{row.reason || ''}</td>
                  <td>
                    <button type="button" className="btn-secondary" aria-expanded={open === row.id} onClick={() => setOpen(open === row.id ? null : row.id)}>
                      {open === row.id ? 'Tutup' : 'Detail'}
                    </button>
                  </td>
                </tr>
                {open === row.id && (
                  <tr>
                    <td colSpan={7}>
                      <Diff row={row} />
                    </td>
                  </tr>
                )}
              </Fragment>
            ))}
          </tbody>
        </table>
      </div>
      <Pagination page={page} pageSize={PAGE_SIZE} total={data.total} onChange={(p) => { setPage(p); setOpen(null) }} />
    </section>
  )
}
