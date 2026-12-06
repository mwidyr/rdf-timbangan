import { formatTon } from '../format.js'
import { SHIFTS } from '../txConfigs.js'
import { useDashboard, useDashboardFilters } from '../dashboard/useDashboard.js'
import { formatDate } from '../time.js'
import FilterSlot from '../components/FilterSlot.jsx'
import PlantSwitch, { PLANT_OPTIONS } from '../components/PlantSwitch.jsx'
import Icon from '../components/Icon.jsx'
import { EmptyState, ErrorBanner, SkeletonCards, SkeletonTable } from '../components/States.jsx'

export const SHIFT_NAMES = { 1: 'Shift 1 (08:00-16:00)', 2: 'Shift 2 (16:00-24:00)', 3: 'Shift 3 (00:00-08:00)' }

const SHIFT_ICON = { 1: 'sun', 2: 'sunset', 3: 'moon' }
// Share of the day total, shown as a small bar under each number like the client mockup.
function Cell({ tone, kg, max }) {
  const w = max > 0 ? Math.round((kg / max) * 100) : 0
  return (
    <td className={`big ${tone}`}>
      {formatTon(kg)}<small>ton</small>
      <div className={`bar ${tone}`}><i style={{ width: `${w}%` }} /></div>
    </td>
  )
}

function Card({ tone, icon, title, kg, trips, testId }) {
  return (
    <div className={`kpi ${tone}`} data-testid={testId}>
      <div className="kpi-head">
        <Icon name={icon} size={40} />
        <h3>{title}</h3>
      </div>
      <div className="kpi-body">
        <div className="kpi-main">
          <span className="kpi-label">Total {tone === 'green' ? 'Tonase' : tone === 'orange' ? 'Terkirim' : 'Produksi'}</span>
          <div><span className="value">{formatTon(kg)}</span><span className="unit">ton</span></div>
        </div>
        {trips != null && tone === 'green' && (
          <div className="kpi-main">
            <span className="kpi-label">Total Ritase</span>
            <div><span className="value">{trips} ritase</span></div>
          </div>
        )}
      </div>
    </div>
  )
}

// Production-side card. A card with no transaction at all in the period says so, instead of a bare
// 0 that looks like a real measurement (for example LFW data that has not been entered yet).
function ProdCard({ title, kg, trips, testId, source }) {
  return (
    <div className="kpi navy" data-testid={testId}>
      <div className="kpi-body">
        <div className="kpi-main">
          <span className="kpi-label">{title}</span>
          <div><span className="value">{formatTon(kg)}</span><span className="unit">ton</span></div>
          {trips === 0 && (
            <span className="badge-pending" title={`Belum ada transaksi ${source} pada tanggal ini`}>
              Belum Masuk Dashboard
            </span>
          )}
        </div>
      </div>
    </div>
  )
}

// Beranda: today's operations at a glance. Same endpoint as Monitoring, so the numbers agree.
export default function Beranda() {
  const [filters, update] = useDashboardFilters()
  const { data, loading, error, updatedAt, reload } = useDashboard(filters)

  const period = filters.date_from === filters.date_to ? formatDate(filters.date_from) : `${formatDate(filters.date_from)} s/d ${formatDate(filters.date_to)}`
  const t = data?.totals

  return (
    <section className="page wide beranda">
      <h1 className="sr-only">Beranda</h1>
      <div className="sec-title"><span>Ringkasan Operasional Hari Ini</span></div>
      <p className="sec-sub">Tanggal : {period} <span className="updated" aria-live="polite">{updatedAt ? `- diperbarui ${updatedAt.toLocaleTimeString('en-GB', { timeZone: 'Asia/Jakarta', hour12: false })}` : ''}</span></p>

      <PlantSwitch value={filters.plant} onChange={(plant) => update({ plant })} />

      <FilterSlot>
      <div className="card filters" role="search" aria-label="Filter">
        <div className="filter-title"><Icon name="filter" size={16} /> FILTER</div>
        <label>
          Tanggal
          <input type="date" value={filters.date_from} aria-label="Tanggal" onChange={(e) => e.target.value && update({ date_from: e.target.value, date_to: e.target.value })} />
        </label>
        <label>
          Shift
          <select value={filters.shift} aria-label="Shift" onChange={(e) => update({ shift: e.target.value })}>
            <option value="">Semua Shift</option>
            {SHIFTS.map((s) => (
              <option key={s.value} value={s.value}>{s.label}</option>
            ))}
          </select>
        </label>
        <button className="with-icon" onClick={reload}><Icon name="refresh" size={16} /> Muat ulang</button>
      </div>
      </FilterSlot>

      {error && <ErrorBanner message={error} stale={Boolean(data)} onRetry={reload} />}
      {loading && !data ? (
        <>
          <SkeletonCards />
          <SkeletonTable />
        </>
      ) : t ? (
        <>
          <div className="cards four wide-first">
            <Card tone="green" icon="truck" title="Total Fresh Waste dari Wilayah" kg={t.fresh_waste.net_kg} trips={t.fresh_waste.trips} testId="card-fresh" />
            <Card tone="navy" icon="factory" title="Total Hasil Produksi RDF MSW" kg={t.rdf_msw.net_kg} trips={t.rdf_msw.trips} testId="card-msw" />
            <Card tone="navy" icon="box" title="Total Hasil Produksi RDF LFW" kg={t.rdf_lfw.net_kg} trips={t.rdf_lfw.trips} testId="card-lfw" />
            <Card tone="orange" icon="truck" title="Total RDF Terkirim" kg={t.delivered.net_kg} trips={t.delivered.trips} testId="card-delivered" />
          </div>

          <div className="sec-title"><span>Hasil Produksi ({PLANT_OPTIONS.find((p) => p.value === filters.plant)?.label ?? 'Gabungan'})</span></div>
          <div className="cards four">
            <ProdCard title="Sampah Lama LFW" kg={t.lfw_feed.net_kg} trips={t.lfw_feed.trips} testId="card-lfw-feed" source="Produksi kategori BAHAN BAKU LFW" />
            <ProdCard title="Residu" kg={t.residue.net_kg} trips={t.residue.trips} testId="card-residue" source="Produksi kategori residu (RESIDU ...)" />
            <ProdCard title="Hasil Produksi (RDF)" kg={t.rdf_msw.net_kg + t.rdf_lfw.net_kg} trips={t.rdf_msw.trips + t.rdf_lfw.trips} testId="card-production" source="Produksi RDF MSW atau RDF LFW" />
          </div>

          <div className="sec-title"><span>Ringkasan per Shift</span></div>
          <div className="card shift-card">
            <div className="table-wrap">
              <table className="table shift-table" aria-label="Ringkasan per Shift">
                <thead>
                  <tr>
                    <th rowSpan={2}>Shift</th>
                    <th colSpan={2} className="g-green">Total Fresh Waste dari Wilayah</th>
                    <th className="g-navy" rowSpan={2}>Total Hasil Produksi RDF MSW (ton)</th>
                    <th className="g-navy" rowSpan={2}>Total Hasil Produksi RDF LFW (ton)</th>
                    <th className="g-orange" rowSpan={2}>Total RDF Terkirim (ton)</th>
                  </tr>
                  <tr>
                    <th className="g-green sub">Tonase (ton)</th>
                    <th className="g-green sub">Ritase</th>
                  </tr>
                </thead>
                <tbody>
                  {data.shifts.map((s) => (
                    <tr key={s.shift}>
                      <td><span className={`shift-dot s${s.shift}`}><Icon name={SHIFT_ICON[s.shift]} size={22} /></span><span className="shift-name">{SHIFT_NAMES[s.shift]}</span></td>
                      <Cell tone="green" kg={s.fresh_waste.net_kg} max={t.fresh_waste.net_kg} />
                      <td className="big green">{s.fresh_waste.trips}<small>ritase</small></td>
                      <Cell tone="navy" kg={s.rdf_msw.net_kg} max={t.rdf_msw.net_kg} />
                      <Cell tone="navy" kg={s.rdf_lfw.net_kg} max={t.rdf_lfw.net_kg} />
                      <Cell tone="orange" kg={s.delivered.net_kg} max={t.delivered.net_kg} />
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <td>Total<span> hari ini</span></td>
                    <td className="big green">{formatTon(t.fresh_waste.net_kg)}<small>ton</small></td>
                    <td className="big green">{t.fresh_waste.trips}<small>ritase</small></td>
                    <td className="big navy">{formatTon(t.rdf_msw.net_kg)}<small>ton</small></td>
                    <td className="big navy">{formatTon(t.rdf_lfw.net_kg)}<small>ton</small></td>
                    <td className="big orange">{formatTon(t.delivered.net_kg)}<small>ton</small></td>
                  </tr>
                </tfoot>
              </table>
            </div>
            {t.receipts.trips + t.outputs.trips === 0 && (
              <EmptyState title="Belum ada transaksi pada periode ini." hint="Ubah tanggal di filter, atau catat timbangan baru di Penerimaan Sampah." />
            )}
          </div>
          <p className="info-note"><Icon name="info" size={18} /> Data diperbarui otomatis setiap 1 menit dari database operasional.</p>
        </>
      ) : null}
    </section>
  )
}
