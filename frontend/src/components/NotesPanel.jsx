import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { todayJakarta } from '../time.js'

const MAX = 255
const dayMonth = (iso) => new Date(`${iso}T00:00:00Z`).toLocaleDateString('id-ID', { day: '2-digit', month: 'short', timeZone: 'UTC' })

// Daily operational notes beside the production chart. Everyone reads; Pengawas and SPV write.
export default function NotesPanel({ canWrite }) {
  const [items, setItems] = useState([])
  const [loadError, setLoadError] = useState('')
  const [body, setBody] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      const res = await api.get('/daily-notes/', { params: { limit: 10 } })
      setItems(res.data?.items ?? [])
      setLoadError('')
    } catch (err) {
      setLoadError(errorMessage(err, 'Catatan tidak dapat dimuat.'))
    }
  }, [])
  useEffect(() => {
    load()
  }, [load])

  async function submit(e) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.post('/daily-notes/', { note_date: todayJakarta(), body })
      setBody('')
      await load()
    } catch (err) {
      setError(errorMessage(err, 'Catatan tidak dapat disimpan.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="card notes-panel">
      <h2>Catatan Harian</h2>
      {canWrite && (
        <form onSubmit={submit} aria-label="Tulis catatan harian">
          <textarea
            aria-label="Catatan harian"
            placeholder="Tulis catatan harian..."
            maxLength={MAX}
            rows={4}
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
          <p className="muted">{body.length}/{MAX}</p>
          {error && <p className="error" role="alert">{error}</p>}
          <button type="submit" disabled={busy || body.trim() === ''}>Simpan Catatan</button>
        </form>
      )}
      {loadError && <p className="error" role="alert">{loadError}</p>}
      {!loadError && items.length === 0 && <p className="muted">Belum ada catatan.</p>}
      <ul className="notes-list">
        {items.map((n) => (
          <li key={n.id}>
            <strong>{dayMonth(n.note_date)}:</strong> {n.body}
            <small className="muted"> ({n.author})</small>
          </li>
        ))}
      </ul>
    </div>
  )
}
