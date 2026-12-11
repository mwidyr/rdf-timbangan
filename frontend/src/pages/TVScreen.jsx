import { useCallback, useEffect, useRef, useState } from 'react'
import { useLocation, useParams } from 'react-router-dom'
import { api } from '../api.js'
import Logos from '../components/Logos.jsx'

// The panel is 384 x 192 px (client, 3 Dec 2026). The layout is drawn at exactly that size and
// scaled to whatever viewport it is shown in, so on the real panel the scale is 1 and on a PC the
// same screen can be previewed.
const W = 384
const H = 192

export const SCREEN_TITLES = {
  lama: 'Hanggar Sampah Lama',
  baru: 'Hanggar Sampah Baru',
  kontrol: 'Control Room',
}

const tonFmt = new Intl.NumberFormat('id-ID', { minimumFractionDigits: 1, maximumFractionDigits: 1 })
const ton = (kg) => tonFmt.format(kg / 1000)
const clock = (iso) => new Date(iso).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false, timeZone: 'Asia/Jakarta' })

// The panel has room for six rows. More regions than that: the first five, the rest summed as "Lainnya".
const MAX_ROWS = 6
export function visibleRegions(regions) {
  if (regions.length <= MAX_ROWS) return regions
  const rest = regions.slice(MAX_ROWS - 1)
  return [...regions.slice(0, MAX_ROWS - 1), { region: 'Lainnya', net_kg: rest.reduce((a, r) => a + r.net_kg, 0), trips: rest.reduce((a, r) => a + r.trips, 0) }]
}
const shortName = (name) => name.replace(/^JAKARTA\s+/i, '').toLowerCase().replace(/(^|\s|-)\S/g, (c) => c.toUpperCase())

function Column({ tone, label, received }) {
  return (
    <div className={`tv-col ${tone}`} data-testid={`tv-${tone}`}>
      <div className="tv-label">{label}</div>
      <div className="tv-value">{received ? ton(received.net_kg) : '-'}<span className="tv-unit"> ton</span></div>
      <div className="tv-trips">{received ? `${received.trips} ritase` : ''}</div>
      <ul className="tv-regions">
        {received && visibleRegions(received.regions).map((r) => (
          <li key={r.region}><span>{shortName(r.region)}</span><b>{ton(r.net_kg)}</b></li>
        ))}
      </ul>
    </div>
  )
}

// Public, read-only screen: waste received from the regions today, Fresh Waste and TPS 3R. It keeps
// the last numbers on screen and says so when the server cannot be reached.
export default function TVScreen() {
  const { slug } = useParams()
  // The token rides in the URL fragment (#token=...), which a browser never sends to the server, so it
  // stays out of nginx and backend logs; the API call carries it in a header.
  const token = new URLSearchParams(useLocation().hash.replace(/^#/, '')).get('token') || ''
  const [data, setData] = useState(null)
  const [offline, setOffline] = useState(false)
  const [denied, setDenied] = useState(false)
  const [fit, setFit] = useState({ scale: 1, x: 0, y: 0 })
  const timer = useRef(null)

  const load = useCallback(async () => {
    try {
      const res = await api.get(`/tv/${encodeURIComponent(slug)}`, { headers: { 'X-Screen-Token': token } })
      setData(res.data)
      setOffline(false)
      setDenied(false)
      return res.data.refresh_seconds
    } catch (err) {
      if (err?.response?.status === 403) setDenied(true)
      else setOffline(true)
      return undefined
    }
  }, [slug, token])

  useEffect(() => {
    let alive = true
    const tick = async () => {
      const seconds = await load()
      if (alive) timer.current = setTimeout(tick, (seconds || 60) * 1000)
    }
    tick()
    return () => {
      alive = false
      clearTimeout(timer.current)
    }
  }, [load])

  useEffect(() => {
    // Centered, so a viewport with another aspect ratio gets bars instead of a stage in a corner.
    const place = () => {
      const scale = Math.min(window.innerWidth / W, window.innerHeight / H)
      setFit({ scale, x: (window.innerWidth - W * scale) / 2, y: (window.innerHeight - H * scale) / 2 })
    }
    place()
    window.addEventListener('resize', place)
    return () => window.removeEventListener('resize', place)
  }, [])

  const title = SCREEN_TITLES[slug] || 'Layar Produksi'
  return (
    <div className="tv-root">
      <div className="tv-stage" style={{ width: W, height: H, transform: `translate(${fit.x}px, ${fit.y}px) scale(${fit.scale})` }}>
        <header className="tv-head">
          <Logos className="logos-tv" />
          <h1>{title}</h1>
          <span>{denied ? '' : data ? clock(data.updated_at) : ''}</span>
        </header>
        {denied ? (
          <p className="tv-msg" role="alert">Tautan layar tidak valid</p>
        ) : (
          <div className="tv-cols">
            <Column tone="fresh" label="FRESH WASTE" received={data?.fresh_waste} />
            <Column tone="tps" label="TPS 3R" received={data?.tps3r} />
          </div>
        )}
        {offline && <div className="tv-offline" role="status">TIDAK TERHUBUNG</div>}
      </div>
    </div>
  )
}
