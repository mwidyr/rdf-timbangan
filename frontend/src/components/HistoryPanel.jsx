import { useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { ACTION_LABEL, Diff } from '../pages/AuditLog.jsx'
import { formatDateTime } from '../time.js'

// Change history of one transaction (create, update, delete), newest first, from the audit log.
// A change that touched only the verification status is a verification, not an edit of the data.
function actionLabel(h) {
  const keys = Object.keys(h.new_values || {})
  if (h.action === 'update' && keys.length === 1 && keys[0] === 'verification_status') return 'Verifikasi'
  return ACTION_LABEL[h.action] || h.action
}

export default function HistoryPanel({ endpoint, row, onClose }) {
  const [items, setItems] = useState(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    api
      .get(`${endpoint}${row.id}/history`)
      .then((res) => alive && setItems(res.data.items))
      .catch((err) => alive && setError(errorMessage(err, 'Riwayat tidak dapat dimuat.')))
    return () => {
      alive = false
    }
  }, [endpoint, row.id])

  return (
    <section className="card" aria-label="Riwayat perubahan">
      <h2>Riwayat perubahan {row.plate_no}</h2>
      {error && <p className="error" role="alert">{error}</p>}
      {!error && items === null && <p className="muted">Memuat...</p>}
      {items?.length === 0 && <p className="muted">Belum ada riwayat.</p>}
      {items?.map((h) => (
        <div key={h.id}>
          <p>
            <strong>{actionLabel(h)}</strong> · {formatDateTime(h.occurred_at)} · {h.full_name || h.username || 'Sistem'}
            {h.reason ? ` · ${h.reason}` : ''}
          </p>
          <Diff row={h} />
        </div>
      ))}
      <div className="actions">
        <button type="button" className="btn-secondary" onClick={onClose}>Tutup</button>
      </div>
    </section>
  )
}
