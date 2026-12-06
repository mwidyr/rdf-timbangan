import { useEffect, useState } from 'react'
import { api } from '../api.js'

// The number on the "Menunggu Persetujuan" menu item: requests waiting for this user's decision plus
// own approved requests that are ready to be used. Polled once a minute and refreshed on demand.
const listeners = new Set()
export const refreshBadge = () => listeners.forEach((fn) => fn())

export function useBadge(enabled) {
  const [count, setCount] = useState(0)
  useEffect(() => {
    if (!enabled) return undefined
    let alive = true
    const load = () =>
      api
        .get('/edit-requests/count')
        .then((r) => alive && setCount(r.data.badge))
        .catch(() => {})
    load()
    listeners.add(load)
    const t = setInterval(load, 60000)
    return () => {
      alive = false
      listeners.delete(load)
      clearInterval(t)
    }
  }, [enabled])
  return count
}
