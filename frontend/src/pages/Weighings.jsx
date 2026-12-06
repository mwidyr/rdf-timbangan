import { useCallback, useEffect, useMemo, useState } from 'react'
import { api, errorMessage } from '../api.js'
import Pagination from '../components/Pagination.jsx'
import SortHeader from '../components/SortHeader.jsx'
import { formatKg, formatTon } from '../format.js'
import { SHIFTS, VERIFICATION } from '../txConfigs.js'
import { formatDate, formatTime } from '../time.js'

const PAGE_SIZE = 50
const KIND_TABS = [
  { value: '', label: 'Semua' },
  { value: 'receipt', label: 'Penerimaan' },
  { value: 'production', label: 'Produksi' },
  { value: 'delivery', label: 'Pengiriman' },
]
const KIND_LABEL = { receipt: 'Penerimaan', production: 'Produksi', delivery: 'Pengiriman' }

// The combined read-only "Timbangan" view: every weighing in one list. Entry happens in the
// Penerimaan, Produksi and Pengiriman tabs.
export default function Weighings() {
  const [filters, setFilters] = useState({ kind: '', date_from: '', date_to: '', shift: '', status: '', q: '' })
  const [page, setPage] = useState(1)
  const [sort, setSort] = useState(null)
  const [data, setData] = useState({ items: [], total: 0, summary: { count: 0, net_kg: 0 } })
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const params = useMemo(() => {
    const p = { page, page_size: PAGE_SIZE }
    for (const [k, v] of Object.entries(filters)) if (v !== '') p[k] = v
    if (sort) {
      p.sort = sort.key
      p.dir = sort.dir
    }
    return p
  }, [filters, page, sort])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await api.get('/weighings/', { params })
      setData(r.data)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [params])

  useEffect(() => {
    load()
  }, [load])

  const changeSort = (next) => {
    setSort(next)
    setPage(1)
  }

  const set = (name) => (e) => {
    setFilters({ ...filters, [name]: e.target.value })
    setPage(1)
  }

  return (
    <section className="page wide">
      <h1>Timbangan</h1>
      <p className="muted">Semua transaksi timbang dalam satu daftar. Untuk menambah atau mengubah data, pakai tab Penerimaan Sampah, Produksi, atau Pengiriman.</p>

      <div className="tabs" role="tablist" aria-label="Jenis transaksi">
        {KIND_TABS.map((t) => (
          <button key={t.value} role="tab" aria-selected={filters.kind === t.value} className={'tab' + (filters.kind === t.value ? ' active' : '')} onClick={() => { setFilters({ ...filters, kind: t.value }); setPage(1) }}>
            {t.label}
          </button>
        ))}
      </div>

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
          Shift
          <select value={filters.shift} onChange={set('shift')} aria-label="Shift">
            <option value="">Semua</option>
            {SHIFTS.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          Verifikasi
          <select value={filters.status} onChange={set('status')} aria-label="Verifikasi">
            <option value="">Semua</option>
            {VERIFICATION.map((v) => (
              <option key={v.value} value={v.value}>
                {v.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          Cari plat
          <input value={filters.q} onChange={set('q')} aria-label="Cari plat" />
        </label>
      </div>

      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <p className="summary" aria-live="polite">
        {data.summary.count} transaksi, total netto <strong>{formatTon(data.summary.net_kg)} ton</strong>
      </p>

      {loading ? (
        <p className="muted">Memuat...</p>
      ) : data.items.length === 0 ? (
        <p className="muted">Belum ada transaksi untuk filter ini.</p>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <SortHeader label="Waktu masuk" sortKey="time_in" sort={sort} onSort={changeSort} />
                <th>Jenis</th>
                <SortHeader label="Shift" sortKey="shift" sort={sort} onSort={changeSort} />
                <SortHeader label="Kategori" sortKey="category" sort={sort} onSort={changeSort} />
                <th>Plat</th>
                <th>Asal / Tujuan</th>
                <th className="num">Masuk (kg)</th>
                <th className="num">Keluar (kg)</th>
                <th className="num">Netto (kg)</th>
                <th>Petugas</th>
                <th>Verifikasi</th>
              </tr>
            </thead>
            <tbody>
              {data.items.map((r) => (
                <tr key={`${r.kind}-${r.id}`}>
                  <td>{`${formatDate(r.tx_date)} ${formatTime(r.time_in)}`}</td>
                  <td>{KIND_LABEL[r.kind]}</td>
                  <td>{r.shift}</td>
                  <td>{r.category}</td>
                  <td>{r.plate_no}</td>
                  <td>{r.place || '-'}</td>
                  <td className="num">{formatKg(r.weight_in_kg)}</td>
                  <td className="num">{formatKg(r.weight_out_kg)}</td>
                  <td className="num">{formatKg(r.net_kg)}</td>
                  <td>{r.operator_in}</td>
                  <td>{VERIFICATION.find((v) => v.value === r.verification_status)?.label}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <Pagination page={page} pageSize={PAGE_SIZE} total={data.total} onChange={setPage} />
    </section>
  )
}
