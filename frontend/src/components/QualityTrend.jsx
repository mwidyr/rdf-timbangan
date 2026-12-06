import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { todayJakarta } from '../time.js'

const PLANTS = [
  { value: 'gabungan', label: 'Gabungan' },
  { value: 'msw', label: 'MSW' },
  { value: 'lfw', label: 'LFW' },
]
const RANGES = [7, 14, 30]
const fmt = (v) => v.toLocaleString('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 })
const dayMonth = (iso) => new Date(`${iso}T00:00:00Z`).toLocaleDateString('id-ID', { day: '2-digit', month: 'short', timeZone: 'UTC' })

// Line chart on a fixed 0-10 scale; days without a score leave a gap instead of a zero. The dashed
// line is the average of the days that have a score. Plain SVG like BarChart.
function Line({ points }) {
  const W = 960
  const H = 220
  const pad = { l: 32, r: 28, t: 12, b: 26 }
  const x = (i) => pad.l + (i * (W - pad.l - pad.r)) / (points.length - 1)
  const y = (v) => pad.t + (H - pad.t - pad.b) * (1 - v / 10)
  const labelEvery = points.length <= 8 ? 1 : points.length <= 16 ? 2 : 5
  const scored = points.map((p, i) => ({ ...p, i })).filter((p) => p.score != null)
  const avg = scored.length ? scored.reduce((s, p) => s + p.score, 0) / scored.length : null
  // One path segment per run of consecutive scored days.
  const segments = []
  points.forEach((p, i) => {
    if (p.score == null) return
    const last = segments[segments.length - 1]
    if (last && last.end === i - 1) {
      last.d += ` L${x(i)},${y(p.score)}`
      last.end = i
    } else segments.push({ d: `M${x(i)},${y(p.score)}`, end: i })
  })
  return (
    <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label={`Quality trend ${points.length} hari terakhir`}>
      {[0, 5, 10].map((v) => (
        <g key={v}>
          <line x1={pad.l} x2={W - pad.r} y1={y(v)} y2={y(v)} stroke="#e2e8f0" />
          <text x={pad.l - 6} y={y(v) + 3} textAnchor="end" fontSize="10" fill="#64748b">{v}</text>
        </g>
      ))}
      {avg != null && <line x1={pad.l} x2={W - pad.r} y1={y(avg)} y2={y(avg)} stroke="#64748b" strokeDasharray="4 4" />}
      {segments.map((s) => (
        <path key={s.d} d={s.d} fill="none" stroke="#123a63" strokeWidth="2" />
      ))}
      {scored.map((p) => (
        <g key={p.date}>
          <circle cx={x(p.i)} cy={y(p.score)} r="4" fill="#123a63">
            <title>{`${dayMonth(p.date)}: ${fmt(p.score)}`}</title>
          </circle>
          {/* The real value sits next to each point so nobody has to read it off the axis; below the point when it would clip at the top. */}
          <text x={x(p.i)} y={p.score > 9 ? y(p.score) + 17 : y(p.score) - 9} textAnchor="middle" fontSize="11" fontWeight="600" fill="#123a63">{fmt(p.score)}</text>
        </g>
      ))}
      {points.map((p, i) => (
        // Long ranges label every few days; the last day (today) always keeps its label.
        (points.length - 1 - i) % labelEvery === 0 && <text key={p.date} x={x(i)} y={H - 8} textAnchor="middle" fontSize="10" fill="#64748b">{dayMonth(p.date)}</text>
      ))}
    </svg>
  )
}

// Quality Trend for the last 7, 14 or 30 days (7 is what the client asked for). Everyone reads; Pengawas and SPV enter a score per date and plant.
export default function QualityTrend({ canWrite }) {
  const [plant, setPlant] = useState('gabungan')
  const [days, setDays] = useState(7)
  const [points, setPoints] = useState([])
  const [loadError, setLoadError] = useState('')
  const [form, setForm] = useState({ tx_date: todayJakarta(), plant: 'msw', score: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      const res = await api.get('/quality-trends/', { params: days === 7 ? { plant } : { plant, days } })
      setPoints(res.data?.points ?? [])
      setLoadError('')
    } catch (err) {
      setLoadError(errorMessage(err, 'Quality trend tidak dapat dimuat.'))
    }
  }, [plant, days])
  useEffect(() => {
    load()
  }, [load])

  async function submit(e) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.put('/quality-trends/', { ...form, score: Number(form.score) })
      setForm({ ...form, score: '' })
      await load()
    } catch (err) {
      setError(errorMessage(err, 'Skor tidak dapat disimpan.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="card quality-trend">
      <h2>Quality Trend <small>({days} hari terakhir, skor 0-10)</small></h2>
      <label className="field">
        Plant
        <select value={plant} aria-label="Plant quality trend" onChange={(e) => setPlant(e.target.value)}>
          {PLANTS.map((p) => (
            <option key={p.value} value={p.value}>{p.label}</option>
          ))}
        </select>
      </label>
      <label className="field">
        Rentang
        <select value={days} aria-label="Rentang quality trend" onChange={(e) => setDays(Number(e.target.value))}>
          {RANGES.map((n) => (
            <option key={n} value={n}>{n} hari terakhir</option>
          ))}
        </select>
      </label>
      {loadError && <p className="error" role="alert">{loadError}</p>}
      {points.length > 1 && <Line points={points} />}
      {points.length > 0 && points.every((p) => p.score == null) && <p className="muted">Belum ada skor pada {days} hari terakhir.</p>}
      {canWrite && (
        <>
        <h3 className="form-title">Input skor harian</h3>
        <p className="hint">Skor disimpan per tanggal dan per plant (MSW atau LFW). Pilihan Gabungan di atas hanya tampilan: nilainya rata-rata MSW dan LFW, jadi tidak diisi langsung. Mengisi ulang tanggal dan plant yang sama menggantikan skor lama.</p>
        <form className="fields" onSubmit={submit} aria-label="Input quality trend">
          <label className="field">
            Tanggal
            <input type="date" required max={todayJakarta()} value={form.tx_date} onChange={(e) => setForm({ ...form, tx_date: e.target.value })} />
          </label>
          <label className="field">
            Plant yang diberi skor
            <select value={form.plant} onChange={(e) => setForm({ ...form, plant: e.target.value })}>
              <option value="msw">MSW</option>
              <option value="lfw">LFW</option>
            </select>
          </label>
          <label className="field">
            Skor
            <input type="number" required min="0" max="10" step="0.1" value={form.score} onChange={(e) => setForm({ ...form, score: e.target.value })} />
          </label>
          {error && <p className="error" role="alert">{error}</p>}
          <button type="submit" disabled={busy || form.score === ''}>Simpan skor</button>
        </form>
        </>
      )}
    </div>
  )
}
