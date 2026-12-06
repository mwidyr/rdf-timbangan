import { Fragment, useCallback, useEffect, useMemo, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { downloadExport } from '../download.js'
import { formatKg, formatTon } from '../format.js'
import { PERIODS, periodRange } from '../periods.js'
import { todayJakarta } from '../time.js'
import { SHIFTS } from '../txConfigs.js'

const KINDS = [
  { key: 'penerimaan', label: 'Penerimaan' },
  { key: 'produksi', label: 'Hasil Produksi' },
  { key: 'pengiriman', label: 'Pengiriman' },
]

const pctText = (p) => `${new Intl.NumberFormat('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(p)}%`

// Laporan: receipts, production and deliveries split by product category, with tonnage, trips and
// the share of the period total. The numbers come from the same tables and conditions as the
// dashboard, so they agree for the same filters.
export default function Laporan() {
  const [kind, setKind] = useState('penerimaan')
  const [range, setRange] = useState(() => periodRange('day', todayJakarta()))
  const [shift, setShift] = useState('')
  const [report, setReport] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [exporting, setExporting] = useState(false)

  const params = useMemo(() => {
    const p = { date_from: range[0], date_to: range[1] }
    if (shift) p.shift = shift
    return p
  }, [range, shift])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await api.get(`/reports/${kind}/`, { params })
      setReport(r.data)
      setError('')
    } catch (err) {
      setReport(null)
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [kind, params])

  useEffect(() => {
    load()
  }, [load])

  const exportFile = async () => {
    setExporting(true)
    try {
      await downloadExport(`/reports/${kind}/export`, params, `laporan-${kind}.xlsx`)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setExporting(false)
    }
  }

  const empty = report && report.groups.length === 0

  return (
    <section className="page wide">
      <div className="page-head">
        <h1>Laporan</h1>
        <button type="button" className="btn-secondary" onClick={exportFile} disabled={exporting || !report}>
          {exporting ? 'Menyiapkan...' : 'Ekspor Excel'}
        </button>
      </div>

      <div className="tabs" role="tablist" aria-label="Jenis laporan">
        {KINDS.map((k) => (
          <button key={k.key} role="tab" aria-selected={kind === k.key} className={'tab' + (kind === k.key ? ' active' : '')} onClick={() => setKind(k.key)}>
            {k.label}
          </button>
        ))}
      </div>

      <div className="card filters" role="search" aria-label="Filter">
        <div className="row" role="group" aria-label="Periode cepat">
          {PERIODS.map((p) => (
            <button key={p.key} type="button" className="btn-secondary" onClick={() => setRange(periodRange(p.key, todayJakarta()))}>
              {p.label}
            </button>
          ))}
        </div>
        <label>
          Dari tanggal
          <input type="date" value={range[0]} onChange={(e) => setRange([e.target.value, range[1]])} aria-label="Dari tanggal" />
        </label>
        <label>
          Sampai tanggal
          <input type="date" value={range[1]} onChange={(e) => setRange([range[0], e.target.value])} aria-label="Sampai tanggal" />
        </label>
        <label>
          Shift
          <select value={shift} onChange={(e) => setShift(e.target.value)} aria-label="Shift">
            <option value="">Semua</option>
            {SHIFTS.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </label>
      </div>

      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {loading && !report && <p className="muted">Memuat...</p>}
      {empty && <p className="muted">Tidak ada data pada periode ini.</p>}

      {report && !empty && (
        <div className="table-wrap">
          <table className="table" aria-label={report.title}>
            <thead>
              <tr>
                <th>{report.group_label}</th>
                <th>{report.columns[0]}</th>
                <th>{report.columns[1]}</th>
                <th className="num">Ritase</th>
                <th className="num">Tonase (ton)</th>
                <th className="num">% total</th>
              </tr>
            </thead>
            <tbody>
              {report.groups.map((g) => (
                <Fragment key={g.name}>
                  {g.rows.map((r, i) => (
                    <tr key={i}>
                      <td>{i === 0 ? g.name : ''}</td>
                      <td>{r.d1}</td>
                      <td>{r.d2}</td>
                      <td className="num">{formatKg(r.trips)}</td>
                      <td className="num">{formatTon(r.net_kg)}</td>
                      <td className="num">{pctText(r.pct)}</td>
                    </tr>
                  ))}
                  <tr className="subtotal">
                    <td colSpan={3}>Subtotal {g.name}</td>
                    <td className="num">{formatKg(g.trips)}</td>
                    <td className="num">{formatTon(g.net_kg)}</td>
                    <td className="num">{pctText(g.pct)}</td>
                  </tr>
                </Fragment>
              ))}
            </tbody>
            <tfoot>
              <tr>
                <td colSpan={3}>Total</td>
                <td className="num">{formatKg(report.trips)}</td>
                <td className="num">{formatTon(report.net_kg)}</td>
                <td className="num">{pctText(100)}</td>
              </tr>
            </tfoot>
          </table>
        </div>
      )}
    </section>
  )
}
