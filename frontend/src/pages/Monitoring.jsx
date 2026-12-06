import { useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import FilterSlot from '../components/FilterSlot.jsx'
import Icon from '../components/Icon.jsx'
import { EmptyState, ErrorBanner, SkeletonCards, SkeletonTable } from '../components/States.jsx'
import BarChart from '../components/BarChart.jsx'
import PlantSwitch from '../components/PlantSwitch.jsx'
import NotesPanel from '../components/NotesPanel.jsx'
import QualityTrend from '../components/QualityTrend.jsx'
import { useAuth } from '../auth.jsx'
import { formatKg, formatTon } from '../format.js'
import { useMasters } from '../hooks/useMasters.js'
import { SHIFTS } from '../txConfigs.js'
import { formatDate, formatTime, todayJakarta } from '../time.js'
import { formatPct, pct, seriesOf } from '../dashboard/summary.js'
import { useDashboard, useDashboardFilters } from '../dashboard/useDashboard.js'
import { SHIFT_NAMES } from './Beranda.jsx'

const GRANULARITY = [
  { value: 'day', label: 'Harian' },
  { value: 'week', label: 'Mingguan' },
  { value: 'month', label: 'Bulanan' },
  { value: 'year', label: 'Tahunan' },
]
const KIND_LABEL = { receipt: 'Penerimaan', production: 'Produksi', delivery: 'Pengiriman' }
const FLOW_LABEL = { production: 'Produksi', residue: 'Residu', dual_process: 'Dual proses', movement: 'Pemindahan' }

const iso = (d) => d.toISOString().slice(0, 10)
function presetRange(name) {
  const t = new Date(`${todayJakarta()}T00:00:00Z`)
  const first = (y, m) => new Date(Date.UTC(y, m, 1))
  switch (name) {
    case 'week': return { date_from: iso(new Date(t.getTime() - 6 * 864e5)), date_to: iso(t), granularity: 'day' }
    case 'month': return { date_from: iso(first(t.getUTCFullYear(), t.getUTCMonth())), date_to: iso(t), granularity: 'day' }
    case 'year': return { date_from: iso(first(t.getUTCFullYear(), 0)), date_to: iso(t), granularity: 'month' }
    default: return { date_from: iso(t), date_to: iso(t), granularity: 'day' }
  }
}

// Target line under a KPI: the target and the achievement, or "belum diatur" (never 0%).
function Target({ actual, target, unit = 'ton', kg = true }) {
  if (target == null) return <div className="sub">Target belum diatur</div>
  const shown = kg ? formatTon(target) : target
  const p = pct(actual, target)
  return (
    <div className="sub">
      Target {shown} {unit}{target > 0 ? ` - tercapai ${formatPct(p)}` : ''}
    </div>
  )
}

function Kpi({ tone, icon, title, kg, sub, testId, target }) {
  return (
    <div className={`kpi mon ${tone}`} data-testid={testId}>
      <Icon name={icon} size={54} className="kpi-icon" />
      <div className="kpi-text">
        <h3>{title} <small>(ton)</small></h3>
        <div>
          <span className="value">{kg == null ? sub : formatTon(kg)}</span>
          {kg != null && <span className="unit">ton</span>}
        </div>
        {kg != null && sub}
        <Target actual={kg} target={target} />
      </div>
    </div>
  )
}

// Achievement against a target, told in words as well as color: green only when reached.
function status(value, target) {
  if (target == null || value == null) return { label: 'Target belum diatur', tone: 'neutral' }
  if (value >= target) return { label: 'Target tercapai', tone: 'good' }
  return { label: 'Di bawah target', tone: 'low' }
}

// Half-circle gauge for the efficiency; the arc length is the percentage, capped at 100.
function Gauge({ value, tone }) {
  const v = Math.max(0, Math.min(100, value ?? 0))
  const len = Math.PI * 70
  return (
    <svg viewBox="0 0 180 110" className={`gauge ${tone}`} role="img" aria-label="Efisiensi produksi">
      <path d="M20 90 A70 70 0 0 1 160 90" className="gauge-track" fill="none" strokeWidth="18" strokeLinecap="round" />
      <path d="M20 90 A70 70 0 0 1 160 90" className="gauge-fill" fill="none" strokeWidth="18" strokeLinecap="round" strokeDasharray={`${(v / 100) * len} ${len}`} />
    </svg>
  )
}

function Ring({ value, tone }) {
  const v = Math.max(0, Math.min(100, value ?? 0))
  const c = 2 * Math.PI * 30
  return (
    <svg viewBox="0 0 80 80" className={`ring ${tone}`} aria-hidden="true">
      <circle cx="40" cy="40" r="30" fill="none" className="gauge-track" strokeWidth="9" />
      <circle cx="40" cy="40" r="30" fill="none" className="gauge-fill" strokeWidth="9" strokeDasharray={`${(v / 100) * c} ${c}`} transform="rotate(-90 40 40)" strokeLinecap="round" />
      <text x="40" y="45" textAnchor="middle" fontSize="15" fontWeight="700" className="ring-text">{Math.round(v)}%</text>
    </svg>
  )
}

const kgOfSeries = (points, name) => points.filter((p) => p.series === name).reduce((a, p) => a + p.net_kg, 0)

// Small summary box beside a trend chart: [label, value, tone] rows.
function SideSum({ title, rows }) {
  return (
    <aside className="side-sum">
      <h4>{title}</h4>
      {rows.map(([label, value, tone]) => (
        <div key={label} className="row-sum"><span>{label}</span><strong className={tone}>{value}</strong></div>
      ))}
    </aside>
  )
}

const sumTrips = (points) => points.reduce((a, p) => a + p.trips, 0)
const sumKg = (points) => points.reduce((a, p) => a + p.net_kg, 0)

export default function Monitoring() {
  const { user } = useAuth()
  const [filters, update] = useDashboardFilters()
  const { data, loading, error, updatedAt, reload } = useDashboard(filters)
  const { masters } = useMasters(['receipt-categories', 'regions', 'origins', 'locations', 'production-lines'])
  const [latestTab, setLatestTab] = useState('')

  const origins = useMemo(
    () => masters.origins.filter((o) => !filters.region_id || String(o.region_id) === String(filters.region_id)),
    [masters.origins, filters.region_id],
  )
  const set = (name) => (e) => update({ [name]: e.target.value })
  const t = data?.totals
  const latest = (data?.latest || []).filter((r) => !latestTab || r.kind === latestTab)

  return (
    <section className="page wide">
      <div className="page-head">
        <h1 className="sr-only">Monitoring</h1>
        <span className="updated" aria-live="polite">{updatedAt ? `Diperbarui ${updatedAt.toLocaleTimeString('en-GB', { timeZone: 'Asia/Jakarta', hour12: false })}` : ''}</span>
      </div>

      <PlantSwitch value={filters.plant} onChange={(plant) => update({ plant })} />

      <FilterSlot>
      <div className="card filters" role="search" aria-label="Filter">
        <div className="filter-title"><Icon name="filter" size={16} /> FILTER</div>
        <div className="presets" role="group" aria-label="Periode cepat">
          <button className="btn-secondary" onClick={() => update(presetRange('today'))}>Hari ini</button>
          <button className="btn-secondary" onClick={() => update(presetRange('week'))}>7 hari</button>
          <button className="btn-secondary" onClick={() => update(presetRange('month'))}>Bulan ini</button>
          <button className="btn-secondary" onClick={() => update(presetRange('year'))}>Tahun ini</button>
        </div>
        <label>Dari tanggal<input type="date" aria-label="Dari tanggal" value={filters.date_from} onChange={(e) => e.target.value && update({ date_from: e.target.value })} /></label>
        <label>Sampai tanggal<input type="date" aria-label="Sampai tanggal" value={filters.date_to} onChange={(e) => e.target.value && update({ date_to: e.target.value })} /></label>
        <label>Tampilan
          <select aria-label="Tampilan" value={filters.granularity} onChange={set('granularity')}>
            {GRANULARITY.map((g) => <option key={g.value} value={g.value}>{g.label}</option>)}
          </select>
        </label>
        <label>Shift
          <select aria-label="Shift" value={filters.shift} onChange={set('shift')}>
            <option value="">Semua Shift</option>
            {SHIFTS.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
          </select>
        </label>
        <label>Jenis sampah
          <select aria-label="Jenis sampah" value={filters.receipt_category_id} onChange={set('receipt_category_id')}>
            <option value="">Semua</option>
            {masters['receipt-categories'].filter((c) => c.is_active).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
        <label>Wilayah
          <select aria-label="Wilayah" value={filters.region_id} onChange={(e) => update({ region_id: e.target.value, origin_id: '' })}>
            <option value="">Semua</option>
            {masters.regions.filter((c) => c.is_active).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
        <label>Kecamatan / asal
          <select aria-label="Kecamatan / asal" value={filters.origin_id} onChange={set('origin_id')}>
            <option value="">Semua</option>
            {origins.filter((c) => c.is_active).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
        <label>Offtaker
          <select aria-label="Offtaker" value={filters.offtaker_id} onChange={set('offtaker_id')}>
            <option value="">Semua</option>
            {masters.locations.filter((c) => c.is_active && c.is_offtaker).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
        <label>Line
          <select aria-label="Line" value={filters.line_id} onChange={set('line_id')}>
            <option value="">Semua</option>
            {masters['production-lines'].filter((c) => c.is_active).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
        <button className="btn-secondary" onClick={reload}>Muat ulang</button>
      </div>
      </FilterSlot>
      <p className="muted">Jenis sampah, wilayah, dan asal menyaring penerimaan. Offtaker dan Line menyaring produksi dan pengiriman. Periode dan shift berlaku untuk semuanya.</p>

      {error && <ErrorBanner message={error} stale={Boolean(data)} onRetry={reload} />}
      {loading && !data && (
        <>
          <SkeletonCards />
          <SkeletonTable />
        </>
      )}

      {t && (
        <>
          <div className="cards four">
            <Kpi tone="green" icon="truck" title="Sampah Masuk" kg={t.waste_in.net_kg} sub={<div className="sub">{t.waste_in.trips} ritase</div>} testId="kpi-waste" target={data.targets.waste_in_kg} />
            <Kpi tone="navy" icon="factory" title="RDF Diproduksi" kg={t.rdf_msw.net_kg + t.rdf_lfw.net_kg} sub={<div className="sub">MSW {formatTon(t.rdf_msw.net_kg)} - LFW {formatTon(t.rdf_lfw.net_kg)}</div>} testId="kpi-rdf" target={data.targets.rdf_produced_kg} />
            <Kpi tone="orange" icon="truck" title="RDF Terkirim" kg={t.delivered.net_kg} sub={<div className="sub">{t.delivered.trips} ritase</div>} testId="kpi-delivered" target={data.targets.rdf_delivered_kg} />
            <div className="kpi mon neutral" data-testid="kpi-days">
              <Icon name="calendar" size={54} className="kpi-icon" />
              <div className="kpi-text">
              <h3>Hari Operasi</h3>
              <div><span className="value">{data.operating_days}</span><span className="unit">{data.targets.operating_days != null ? `/ ${data.targets.operating_days} hari` : 'hari ada transaksi'}</span></div>
              {data.targets.operating_days == null && <div className="sub">Target belum diatur</div>}
              </div>
            </div>
          </div>

          <div className="panel-grid production-notes" style={{ marginTop: 16 }}>
            <div className="card">
              <h2>Tren Produksi RDF <small>(ton)</small></h2>
              <p className="chart-note">Isi: total netto RDF hasil produksi per tanggal (per minggu bila tampilan mingguan), ditumpuk per jenis RDF (MSW dan LFW). Angka di kiri atas sumbu adalah nilai tertinggi; arahkan kursor ke batang untuk melihat angkanya.</p>
              <div className="trend">
                <BarChart points={data.trends.production} granularity={data.period.granularity} label="Tren produksi RDF (ton)" />
                <SideSum title="Ringkasan Produksi (ton)" rows={[['RDF', formatTon(sumKg(data.trends.production)), 'green'], ['Total Output', formatTon(sumKg(data.trends.production)), 'dark']]} />
              </div>
              <p className="summary sr-only">Total {formatTon(sumKg(data.trends.production))} ton</p>
            </div>
            <NotesPanel canWrite={user.role === 'plant_manager' || user.role === 'plant_head'} />
          </div>
          <div style={{ marginTop: 16 }}>
            <QualityTrend canWrite={user.role === 'plant_manager' || user.role === 'plant_head'} />
          </div>

          <div className="panel-grid three" style={{ marginTop: 16 }}>
            <div className="card">
              <h2>Tren Penerimaan Sampah <small>(ton)</small></h2>
              <p className="chart-note">Isi: total netto sampah yang diterima per tanggal, ditumpuk per kategori (misalnya Fresh Waste dan TPS 3R). Kotak di kanan menjumlahkan tiap kategori pada periode terpilih.</p>
              <div className="trend">
                <BarChart points={data.trends.receipts} granularity={data.period.granularity} label="Tren penerimaan sampah (ton)" />
                <SideSum title="Ringkasan Penerimaan (ton)" rows={[...seriesOf(data.trends.receipts).map((n, i) => [n, formatTon(kgOfSeries(data.trends.receipts, n)), i ? 'navy' : 'green']), ['Total', formatTon(sumKg(data.trends.receipts)), 'dark']]} />
              </div>
              <p className="summary sr-only">Total {formatTon(sumKg(data.trends.receipts))} ton, {sumTrips(data.trends.receipts)} ritase</p>
            </div>
            <div className="card">
              <h2>Tren Kiriman RDF ke Offtaker <small>(ton)</small></h2>
              <p className="chart-note">Isi: netto RDF yang dikirim ke offtaker per tanggal, satu batang per offtaker. Kotak di kanan memuat total ritase, total terkirim, dan sisa stok seluruh lokasi.</p>
              <div className="trend">
                <BarChart grouped points={data.trends.deliveries} granularity={data.period.granularity} label="Tren pengiriman RDF (ton)" />
                <SideSum title="Ringkasan Pengiriman (ton)" rows={[['Total Ritase', sumTrips(data.trends.deliveries), 'navy'], ['Total Terkirim', formatTon(sumKg(data.trends.deliveries)), 'green'], ['Sisa Stock', formatTon(data.stock_total_kg), 'accent']]} />
              </div>
              <p className="summary sr-only">{sumTrips(data.trends.deliveries)} ritase, terkirim {formatTon(sumKg(data.trends.deliveries))} ton, sisa stok {formatTon(data.stock_total_kg)} ton</p>
            </div>
            <div className="card" data-testid="efficiency">
              <h2>Efisiensi Produksi</h2>
              <div className="gauge-wrap">
                <Gauge value={data.efficiency_pct} tone={status(data.efficiency_pct, data.targets.efficiency_pct).tone} />
                <div className="value gauge-value">{formatPct(data.efficiency_pct)}</div>
              </div>
              <p className="muted">= (RDF MSW + RDF LFW) / Sampah Masuk x 100. Rumus rekomendasi sampai ada rumus resmi dari client.</p>
              {data.efficiency_pct == null && <p className="muted">Belum ada sampah masuk pada periode ini.</p>}
              <div className="sub">Target efisiensi {formatPct(data.targets.efficiency_pct)}</div>
              <span className={`status ${status(data.efficiency_pct, data.targets.efficiency_pct).tone}`}>{status(data.efficiency_pct, data.targets.efficiency_pct).label}</span>
            </div>
            <div className="card" data-testid="ritase">
              <h2><Icon name="truck" size={20} /> Ritase dan Kendaraan</h2>
              <div className="ring-row"><Ring value={pct(t.receipts.trips, data.targets.daily_vehicles)} tone={status(t.receipts.trips, data.targets.daily_vehicles).tone} /><p><strong>{t.receipts.trips}</strong> kendaraan masuk (penerimaan)</p></div>
              <Target actual={t.receipts.trips} target={data.targets.daily_vehicles} unit="kendaraan" kg={false} />
              <div className="ring-row"><Ring value={pct(t.outputs.trips, data.targets.daily_trips)} tone={status(t.outputs.trips, data.targets.daily_trips).tone} /><p><strong>{t.outputs.trips}</strong> ritase produksi dan pengiriman</p></div>
              <Target actual={t.outputs.trips} target={data.targets.daily_trips} unit="ritase" kg={false} />
            </div>
          </div>

          <div className="card">
            <h2><Icon name="clock" size={20} /> Kinerja per Shift</h2>
            <div className="table-wrap">
              <table className="table" aria-label="Kinerja per Shift">
                <thead>
                  <tr><th>Shift</th><th className="num">Sampah masuk (ton)</th><th className="num">RDF diproduksi (ton)</th><th className="num">RDF terkirim (ton)</th><th className="num">Ritase</th></tr>
                </thead>
                <tbody>
                  {data.shifts.map((s) => (
                    <tr key={s.shift}>
                      <td>{SHIFT_NAMES[s.shift]}</td>
                      <td className="num">{formatTon(s.waste_in.net_kg)}</td>
                      <td className="num">{formatTon(s.rdf_msw.net_kg + s.rdf_lfw.net_kg)}</td>
                      <td className="num">{formatTon(s.delivered.net_kg)}</td>
                      <td className="num">{s.receipts.trips + s.outputs.trips}</td>
                    </tr>
                  ))}
                </tbody>
                <tfoot>
                  <tr>
                    <td>Total</td>
                    <td className="num">{formatTon(t.waste_in.net_kg)}</td>
                    <td className="num">{formatTon(t.rdf_msw.net_kg + t.rdf_lfw.net_kg)}</td>
                    <td className="num">{formatTon(t.delivered.net_kg)}</td>
                    <td className="num">{t.receipts.trips + t.outputs.trips}</td>
                  </tr>
                </tfoot>
              </table>
            </div>
            <p className="muted">Persentase kinerja per shift belum ditampilkan sampai client menentukan pembandingnya.</p>
          </div>

          <div className="card" style={{ marginTop: 16 }}>
            <h2><Icon name="truck" size={20} /> KPI Pengemudi Internal <small>(ritase)</small></h2>
            {data.by_driver.length === 0 ? (
              <p className="muted">Belum ada ritase pengemudi internal pada periode ini. Tandai pengemudi internal di Pengaturan, Master Data, Pengemudi.</p>
            ) : (
              <table className="table" aria-label="KPI Pengemudi Internal">
                <thead><tr><th>#</th><th>Pengemudi</th><th className="num">Ritase</th><th className="num">Ton</th><th className="num">Porsi ritase</th></tr></thead>
                <tbody>
                  {data.by_driver.map((d, i) => (
                    <tr key={d.driver}>
                      <td>{i + 1}</td><td>{d.driver}</td><td className="num">{d.trips}</td><td className="num">{formatTon(d.net_kg)}</td>
                      <td className="num">{formatPct(pct(d.trips, data.by_driver.reduce((s, x) => s + x.trips, 0)))}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>

          <div className="panel-grid" style={{ marginTop: 16 }}>
            <div className="card">
              <h2>Ringkasan Hasil Produksi</h2>
              <p className="summary" data-testid="progress">
                RDF MSW {formatTon(t.rdf_msw.net_kg)} ton
                {data.targets.daily_rdf_msw_kg != null ? ` dari target ${formatTon(data.targets.daily_rdf_msw_kg)} ton (${formatPct(pct(t.rdf_msw.net_kg, data.targets.daily_rdf_msw_kg))})` : ' (target belum diatur)'}
                {' - '}RDF LFW {formatTon(t.rdf_lfw.net_kg)} ton
                {data.targets.daily_rdf_lfw_kg != null ? ` dari target ${formatTon(data.targets.daily_rdf_lfw_kg)} ton (${formatPct(pct(t.rdf_lfw.net_kg, data.targets.daily_rdf_lfw_kg))})` : ' (target belum diatur)'}
              </p>
              {data.production_by_category.length === 0 ? <p className="muted">Belum ada produksi pada periode ini.</p> : (
                <table className="table" aria-label="Ringkasan Hasil Produksi">
                  <thead><tr><th>Jenis</th><th>Kategori</th><th className="num">Ton</th><th className="num">Ritase</th></tr></thead>
                  <tbody>
                    {data.production_by_category.map((p) => (
                      <tr key={p.flow + p.category}><td>{FLOW_LABEL[p.flow]}</td><td>{p.category}</td><td className="num">{formatTon(p.net_kg)}</td><td className="num">{p.trips}</td></tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
            <div className="card">
              <h2>Pengiriman per Offtaker dan Produk</h2>
              {data.deliveries_by_offtaker.length === 0 ? <p className="muted">Belum ada pengiriman pada periode ini.</p> : (
                <table className="table" aria-label="Pengiriman per Offtaker">
                  <thead><tr><th>Offtaker</th><th>Produk</th><th className="num">Ton</th><th className="num">Ritase</th></tr></thead>
                  <tbody>
                    {data.deliveries_by_offtaker.map((p) => (
                      <tr key={p.offtaker + p.product}><td>{p.offtaker}</td><td>{p.product}</td><td className="num">{formatTon(p.net_kg)}</td><td className="num">{p.trips}</td></tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>

          <div className="card">
            <h2>Penerimaan Fresh Waste per Wilayah dan Kecamatan</h2>
            {data.by_region.length === 0 ? <p className="muted">Belum ada Fresh Waste pada periode ini.</p> : (
              <div className="table-wrap">
                <table className="table" aria-label="Penerimaan per Wilayah">
                  <thead><tr><th>Wilayah</th><th>Kecamatan / asal</th><th className="num">Ton</th><th className="num">Ritase</th><th className="num">% dari total</th></tr></thead>
                  <tbody>
                    {data.by_region.map((r) => (
                      <tr key={r.region + r.origin}>
                        <td>{r.region}</td><td>{r.origin}</td><td className="num">{formatTon(r.net_kg)}</td><td className="num">{r.trips}</td>
                        <td className="num">{formatPct(t.fresh_waste.net_kg > 0 ? (r.net_kg / t.fresh_waste.net_kg) * 100 : null)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>

          <div className="card">
            <h2><Icon name="stock" size={20} /> Stok per Lokasi (per {formatDate(data.period.date_to)})</h2>
            <div className="table-wrap">
              <table className="table" aria-label="Stok per Lokasi">
                <thead><tr><th>Lokasi</th><th className="num">Saldo awal (ton)</th><th className="num">Masuk (ton)</th><th className="num">Stok (ton)</th></tr></thead>
                <tbody>
                  {data.stock.map((s) => (
                    <tr key={s.location_id}><td>{s.location}</td><td className="num">{formatTon(s.opening_kg)}</td><td className="num">{formatTon(s.in_kg)}</td><td className="num">{formatTon(s.stock_kg)}</td></tr>
                  ))}
                </tbody>
                <tfoot><tr><td>Total</td><td /><td /><td className="num">{formatTon(data.stock_total_kg)}</td></tr></tfoot>
              </table>
            </div>
            <p className="muted">Stok = saldo awal + semua yang masuk ke lokasi. Pengeluaran belum dihitung. <Link to="/stok">Rincian stok</Link></p>
          </div>

          {user.role !== 'viewer' && (
            <div className="card">
              <h2><Icon name="scale" size={20} /> Data Timbangan Terbaru</h2>
              <div className="tabs" role="tablist" aria-label="Jenis data timbangan">
                {[{ value: '', label: 'Semua' }, { value: 'receipt', label: 'Penerimaan' }, { value: 'delivery', label: 'Pengiriman' }].map((x) => (
                  <button key={x.value} role="tab" aria-selected={latestTab === x.value} className={'tab' + (latestTab === x.value ? ' active' : '')} onClick={() => setLatestTab(x.value)}>{x.label}</button>
                ))}
              </div>
              {latest.length === 0 ? <p className="muted">Belum ada transaksi.</p> : (
                <div className="table-wrap">
                  <table className="table" aria-label="Data Timbangan Terbaru">
                    <thead><tr><th>Waktu</th><th>Jenis</th><th>Kategori</th><th>Asal / tujuan</th><th>Plat</th><th className="num">Masuk (kg)</th><th className="num">Keluar (kg)</th><th className="num">Netto (kg)</th><th>Petugas</th><th>Shift</th></tr></thead>
                    <tbody>
                      {latest.map((r) => (
                        <tr key={`${r.kind}-${r.id}`}>
                          <td>{`${formatDate(r.tx_date)} ${formatTime(r.time_in)}`}</td><td>{KIND_LABEL[r.kind]}</td><td>{r.category}</td><td>{r.place || '-'}</td><td>{r.plate_no}</td>
                          <td className="num">{formatKg(r.weight_in_kg)}</td><td className="num">{formatKg(r.weight_out_kg)}</td><td className="num">{formatKg(r.net_kg)}</td><td>{r.operator_in}</td><td>{r.shift}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
              <p><Link to="/timbangan">Lihat semua data</Link></p>
            </div>
          )}
        </>
      )}
    </section>
  )
}
