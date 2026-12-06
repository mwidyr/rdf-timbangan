import { formatTon } from '../format.js'
import { bucketLabel, pivotTrend, seriesOf } from '../dashboard/summary.js'

// Green (brand), navy, orange (the one accent), then neutrals. Series are also named in the legend
// and in each bar's tooltip, so color is never the only cue.
const COLORS = ['#1b7a34', '#123a63', '#c2410c', '#64748b', '#94a3b8', '#334155']

// Stacked bars per date, one segment per series. Plain SVG so there is no chart dependency; the
// values are also readable from each bar's tooltip and from the table the pages show beside it.
export default function BarChart({ points, granularity, label, grouped = false }) {
  const rows = pivotTrend(points)
  const series = seriesOf(points)
  if (rows.length === 0) return <p className="muted">Belum ada data pada periode ini.</p>

  const W = 640
  const H = 220
  const pad = { l: 44, r: 8, t: 8, b: 28 }
  const max = Math.max(...rows.map((r) => (grouped ? Math.max(...series.map((s) => r.values[s] || 0)) : r.total)))
  const slot = (W - pad.l - pad.r) / rows.length - 6
  const bw = grouped ? Math.min(48, slot) : Math.min(48, slot)
  const sw = grouped ? bw / series.length : bw
  const step = (W - pad.l - pad.r) / rows.length
  const y = (v) => pad.t + (H - pad.t - pad.b) * (1 - v / max)

  return (
    <figure className="chart">
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={label}>
        <line x1={pad.l} x2={W - pad.r} y1={y(0)} y2={y(0)} stroke="#cbd5e1" />
        <text x={pad.l - 6} y={pad.t + 10} textAnchor="end" fontSize="10" fill="#64748b">{formatTon(max)}</text>
        <text x={pad.l - 6} y={y(0)} textAnchor="end" fontSize="10" fill="#64748b">0</text>
        {rows.map((r, i) => {
          let acc = 0
          const x = pad.l + i * step + (step - bw) / 2
          return (
            <g key={r.bucket}>
              {series.map((s, si) => {
                const v = r.values[s] || 0
                if (!v) return null
                const base = grouped ? 0 : acc
                const top = y(base + v)
                const h = y(base) - top
                acc += v
                return (
                  <rect key={s} x={grouped ? x + si * sw : x} y={top} width={sw} height={h} fill={COLORS[si % COLORS.length]}>
                    <title>{`${bucketLabel(r.bucket, granularity)} - ${s}: ${formatTon(v)} ton`}</title>
                  </rect>
                )
              })}
              <text x={x + bw / 2} y={H - 10} textAnchor="middle" fontSize="10" fill="#64748b">{bucketLabel(r.bucket, granularity)}</text>
            </g>
          )
        })}
      </svg>
      <figcaption className="legend">
        {series.map((s, i) => (
          <span key={s}>
            <i style={{ background: COLORS[i % COLORS.length] }} /> {s}
          </span>
        ))}
      </figcaption>
    </figure>
  )
}
