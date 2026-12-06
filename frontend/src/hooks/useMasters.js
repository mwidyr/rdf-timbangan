import { useEffect, useState } from 'react'
import { api } from '../api.js'

// Loads the active rows of several master-data lists for dropdowns: useMasters(['regions', 'origins'])
// returns { regions: [...], origins: [...] } (empty arrays until loaded).
export function useMasters(slugs, { includeInactive = false } = {}) {
  const key = slugs.join(',')
  const [data, setData] = useState(() => Object.fromEntries(slugs.map((s) => [s, []])))
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    Promise.all(slugs.map((s) => api.get(`/master/${s}/`, includeInactive ? { params: { include_inactive: true } } : undefined).then((r) => [s, r.data])))
      .then((pairs) => !cancelled && setData(Object.fromEntries(pairs)))
      .catch(() => !cancelled && setError('Gagal memuat pilihan dropdown.'))
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, includeInactive])

  return { masters: data, error }
}
