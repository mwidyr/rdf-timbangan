import { useCallback, useEffect, useRef, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { todayJakarta } from '../time.js'

// Filters live at module level so they survive moving between Beranda and Monitoring within one
// session (docs/05-dashboard-spec.md: "Filter tidak berpindah antar halaman bila tidak diubah").
let saved = null
const blank = () => {
  const d = todayJakarta()
  return { date_from: d, date_to: d, granularity: 'day', shift: '', plant: 'gabungan', receipt_category_id: '', region_id: '', origin_id: '', offtaker_id: '', line_id: '' }
}

export function useDashboardFilters() {
  const [filters, setFilters] = useState(() => saved || blank())
  const update = useCallback((patch) => {
    setFilters((prev) => {
      saved = { ...prev, ...patch }
      return saved
    })
  }, [])
  return [filters, update]
}

export const resetDashboardFilters = () => {
  saved = null
}

// Polls the dashboard endpoint. The data of the last successful load stays on screen when a refresh
// fails, so a network blip does not blank the page.
export function useDashboard(filters, { intervalMs = 60000 } = {}) {
  const [data, setData] = useState(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [updatedAt, setUpdatedAt] = useState(null)
  const seq = useRef(0)

  const load = useCallback(async () => {
    const mine = ++seq.current
    const params = {}
    for (const [k, v] of Object.entries(filters)) if (v !== '') params[k] = v
    try {
      const r = await api.get('/dashboard', { params })
      if (mine !== seq.current) return // a newer request superseded this one
      setData(r.data)
      setError('')
      setUpdatedAt(new Date())
    } catch (err) {
      if (mine === seq.current) setError(errorMessage(err))
    } finally {
      if (mine === seq.current) setLoading(false)
    }
  }, [filters])

  useEffect(() => {
    setLoading(true)
    load()
    const t = intervalMs ? setInterval(load, intervalMs) : null
    return () => t && clearInterval(t)
  }, [load, intervalMs])

  return { data, loading, error, updatedAt, reload: load }
}
