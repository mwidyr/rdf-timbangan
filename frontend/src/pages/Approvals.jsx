import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { useAuth } from '../auth.jsx'
import { PH, PM, WA } from '../nav.js'
import { formatDate, formatDateTime } from '../time.js'
import { refreshBadge } from '../components/useBadge.js'

const STATUS = {
  menunggu_spv: 'Menunggu SPV',
  menunggu_pengawas: 'Menunggu Pengawas',
  disetujui: 'Disetujui, siap dipakai',
  ditolak: 'Ditolak',
  selesai: 'Selesai (sudah dipakai)',
  kedaluwarsa: 'Kedaluwarsa',
}
const ACTION = { edit: 'Ubah', delete: 'Hapus' }
const KIND = { receipt: 'Penerimaan', output: 'Produksi/Pengiriman' }

function Decisions({ r }) {
  return (
    <>
      {r.spv_by && <div>SPV {r.spv_by}: {r.status === 'ditolak' && !r.pengawas_by ? 'menolak' : 'setuju'}{r.spv_note ? ` - ${r.spv_note}` : ''} ({formatDateTime(r.spv_at)})</div>}
      {r.pengawas_by && <div>Pengawas {r.pengawas_by}: {r.status === 'ditolak' ? 'menolak' : 'setuju'}{r.pengawas_note ? ` - ${r.pengawas_note}` : ''} ({formatDateTime(r.pengawas_at)})</div>}
      {r.status === 'disetujui' && r.expires_at && <div>Berlaku sampai {formatDateTime(r.expires_at)}</div>}
    </>
  )
}

function Table({ rows, label, children }) {
  if (rows.length === 0) return <p className="muted">Tidak ada permohonan.</p>
  return (
    <div className="table-wrap">
      <table className="table" aria-label={label}>
        <thead>
          <tr><th>Diajukan</th><th>Pemohon</th><th>Data</th><th>Yang diajukan</th><th>Alasan</th><th>Status</th><th>Keputusan</th>{children && <th />}</tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.id}>
              <td>{formatDateTime(r.created_at)}</td>
              <td>{r.requester}</td>
              <td>{KIND[r.kind]} {formatDate(r.tx_date)}<br /><span className="muted">{r.tx_summary}</span></td>
              <td>{ACTION[r.action]}</td>
              <td>{r.reason}</td>
              <td>{STATUS[r.status]}</td>
              <td><Decisions r={r} /></td>
              {children && <td>{children(r)}</td>}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

// Menunggu Persetujuan: the inbox for SPV and Pengawas, "my requests" for everyone who can file
// one, and the history of closed requests for the two approvers.
export default function Approvals() {
  const { user } = useAuth()
  const decider = user.role === PH || user.role === PM
  const tabs = [
    ...(decider ? [{ key: 'inbox', label: 'Perlu keputusan saya' }] : []),
    ...(user.role === WA || user.role === PH ? [{ key: 'mine', label: 'Permohonan saya' }] : []),
    ...(decider ? [{ key: 'history', label: 'Riwayat' }] : []),
  ]
  const [tab, setTab] = useState(tabs[0].key)
  const [rows, setRows] = useState([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [deciding, setDeciding] = useState(null) // { id, decision }
  const [note, setNote] = useState('')

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await api.get('/edit-requests/', { params: { scope: tab } })
      setRows(r.data)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [tab])

  useEffect(() => {
    load()
  }, [load])

  const submit = async (e) => {
    e.preventDefault()
    // Checked here instead of with the browser's own tooltip, which is in English.
    if (deciding.decision === 'reject' && !note.trim()) {
      setError('Alasan penolakan wajib diisi')
      return
    }
    try {
      await api.post(`/edit-requests/${deciding.id}/decision`, { decision: deciding.decision, note })
      setDeciding(null)
      setNote('')
      setError('')
      await load()
      refreshBadge()
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  return (
    <section className="page wide">
      <h1>Menunggu Persetujuan</h1>
      <p className="muted">
        Permohonan mengubah atau menghapus data di luar batas waktu. Alur: Anggota → SPV → Pengawas; SPV → Pengawas. Izin yang disetujui berlaku satu kali dan kedaluwarsa dalam 24 jam. Semua langkah tercatat di audit log.
      </p>
      <div className="tabs" role="tablist" aria-label="Permohonan">
        {tabs.map((t) => (
          <button key={t.key} role="tab" aria-selected={tab === t.key} className={'tab' + (tab === t.key ? ' active' : '')} onClick={() => setTab(t.key)}>{t.label}</button>
        ))}
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      {deciding && (
        <form className="card tx-form" noValidate onSubmit={submit} aria-label="Keputusan">
          <h2>{deciding.decision === 'approve' ? 'Setujui permohonan' : 'Tolak permohonan'}</h2>
          <label className="field">
            {deciding.decision === 'approve' ? 'Catatan (opsional)' : 'Alasan penolakan (wajib)'}
            <input maxLength={255} aria-required={deciding.decision === 'reject' || undefined} value={note} onChange={(e) => { setNote(e.target.value); setError('') }} />
          </label>
          <div className="actions">
            <button type="submit">{deciding.decision === 'approve' ? 'Setujui' : 'Tolak'}</button>
            <button type="button" className="btn-secondary" onClick={() => setDeciding(null)}>Batal</button>
          </div>
        </form>
      )}
      {loading ? <p className="muted">Memuat...</p> : (
        <Table rows={rows} label={tabs.find((t) => t.key === tab).label}>
          {tab === 'inbox' ? (r) => (
            <div className="actions">
              <button type="button" onClick={() => { setDeciding({ id: r.id, decision: 'approve' }); setNote('') }}>Setujui</button>
              <button type="button" className="btn-secondary danger" onClick={() => { setDeciding({ id: r.id, decision: 'reject' }); setNote('') }}>Tolak</button>
            </div>
          ) : null}
        </Table>
      )}
    </section>
  )
}
