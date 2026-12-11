import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { formatTon } from '../format.js'
import { ErrorBanner, SkeletonTable } from '../components/States.jsx'

// "JAKARTA BARAT" is shown as "Barat" like the client's Excel recap; names without the prefix (UPST) stay.
export const shortRegion = (name) => name.replace(/^JAKARTA\s+/i, '').toLowerCase().replace(/(^|\s|-)\S/g, (c) => c.toUpperCase())
const pct = (part, whole) => (whole > 0 ? `${((part / whole) * 100).toFixed(2).replace('.', ',')}%` : '0,00%')

function RegionTable({ region }) {
  return (
    <table className="table region-table" aria-label={`${region.region}`}>
      <thead>
        <tr><th>{shortRegion(region.region)}</th><th className="num">Tonase</th><th className="num">Rit</th></tr>
      </thead>
      <tbody>
        {region.origins.map((o) => (
          <tr key={o.origin}><td>{o.origin}</td><td className="num">{formatTon(o.net_kg)}</td><td className="num">{o.trips}</td></tr>
        ))}
      </tbody>
      <tfoot>
        <tr><td>Grand Total</td><td className="num">{formatTon(region.net_kg)}</td><td className="num">{region.trips}</td></tr>
      </tfoot>
    </table>
  )
}

function Category({ cat }) {
  return (
    <div className="card region-cat" data-testid={`wilayah-${cat.category}`}>
      <h2>{cat.category} dari Wilayah <small>total {formatTon(cat.total.net_kg)} ton, {cat.total.trips} ritase</small></h2>
      {cat.regions.length === 0 ? (
        <p className="muted">Belum ada penerimaan {cat.category} hari ini.</p>
      ) : (
        <div className="region-grid">
          {cat.regions.map((g) => <RegionTable key={g.region} region={g} />)}
        </div>
      )}
    </div>
  )
}

// Waste received from the regions today, Fresh Waste and TPS 3R side by side. TPS 3R counts as MSW
// feed and is shown apart so a region can be told whether its capacity is met (client, 10 Dec 2026).
// Beranda shows today only; other days are checked in Laporan.
export default function PenerimaanWilayah() {
  const [data, setData] = useState(null)
  const [error, setError] = useState('')

  const load = useCallback(async () => {
    try {
      const r = await api.get('/dashboard/regions')
      setData(r.data)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    }
  }, [])

  useEffect(() => {
    load()
    const t = setInterval(load, 60000)
    return () => clearInterval(t)
  }, [load])

  if (error && !data) return <ErrorBanner message={error} onRetry={load} />
  if (!data) return <SkeletonTable />
  const fresh = data.categories.find((c) => c.category === 'Fresh Waste')
  return (
    <>
      {error && <ErrorBanner message={error} stale onRetry={load} />}
      <div className="cards four">
        <div className="kpi green" data-testid="wilayah-total">
          <div className="kpi-body">
            <div className="kpi-main">
              <span className="kpi-label">Fresh Waste dari Wilayah</span>
              <div><span className="value">{formatTon(fresh.total.net_kg)}</span><span className="unit">ton</span></div>
            </div>
            <div className="kpi-main">
              <span className="kpi-label">Ritase</span>
              <div><span className="value">{fresh.total.trips}</span></div>
            </div>
          </div>
        </div>
        <div className="kpi navy region-share" aria-label="Persentase Fresh Waste per wilayah">
          <div className="kpi-body">
            <ul>
              {fresh.regions.map((g) => (
                <li key={g.region}><span>{shortRegion(g.region)}</span><b>{pct(g.net_kg, fresh.total.net_kg)}</b></li>
              ))}
              {fresh.regions.length === 0 && <li className="muted">Belum ada penerimaan hari ini.</li>}
            </ul>
          </div>
        </div>
      </div>
      {data.categories.map((c) => <Category key={c.category} cat={c} />)}
    </>
  )
}
