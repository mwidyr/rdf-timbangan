import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, errorField, errorMessage } from '../api.js'
import { useAuth } from '../auth.jsx'
import HistoryPanel from '../components/HistoryPanel.jsx'
import Pagination from '../components/Pagination.jsx'
import SortHeader from '../components/SortHeader.jsx'
import TxForm from '../components/TxForm.jsx'
import { downloadExport } from '../download.js'
import { editDecision } from '../editWindow.js'
import { formatKg, formatTon } from '../format.js'
import { useMasters } from '../hooks/useMasters.js'
import { PH, PM, WA } from '../nav.js'
import { SHIFTS, VERIFICATION } from '../txConfigs.js'
import { formatDateTime, fromApiTime, todayJakarta } from '../time.js'

const PAGE_SIZE = 50

// A panel opens above or below the row that was clicked, outside the user's view on a long list.
// The callback is stable, so it scrolls when the panel appears and not on every keystroke inside it.
const scrollIntoViewOnce = (el) => {
  if (el && typeof el.scrollIntoView === 'function') el.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
const EMPTY_FILTERS = { date_from: '', date_to: '', shift: '', status: '', q: '' }

// One transaction tab: filters, totals, the table with row actions, and the add/edit form.
// Receipts, production and deliveries all use it; txConfigs.js says how each differs.
export default function TxPage({ config }) {
  const { user } = useAuth()
  const { masters, error: mastersError } = useMasters(config.masters, { includeInactive: true })
  const [filters, setFilters] = useState(() => ({ ...EMPTY_FILTERS, ...Object.fromEntries(config.filters.map((f) => [f.name, ''])) }))
  const [page, setPage] = useState(1)
  const [sort, setSort] = useState(null) // { key, dir }; null = newest first
  const [data, setData] = useState({ items: [], total: 0, summary: { count: 0, net_kg: 0 } })
  const [loading, setLoading] = useState(true)
  const [listError, setListError] = useState('')
  const [form, setForm] = useState(null) // null = form closed
  const [editingId, setEditingId] = useState(null)
  const [editingRow, setEditingRow] = useState(null) // the row as loaded, to keep what the form cannot show
  const [formError, setFormError] = useState(null)
  const [busy, setBusy] = useState(false)
  // Edit requests of this user, keyed "kind:tx_id:action": they decide what a row offers outside the
  // user's own edit window (an approved one opens the buttons once; a pending one shows its status).
  const [requests, setRequests] = useState({})
  const [requestFor, setRequestFor] = useState(null) // row the request dialog is open for
  const [requestForm, setRequestForm] = useState({ action: 'edit', reason: '' })
  const [requestError, setRequestError] = useState('')
  const [historyFor, setHistoryFor] = useState(null) // row whose change history is open

  const canVerify = user.role === PM || user.role === PH
  const today = todayJakarta()

  const params = useMemo(() => {
    const p = { ...config.baseParams, page, page_size: PAGE_SIZE }
    for (const [k, v] of Object.entries(filters)) if (v !== '') p[k] = v
    if (sort) {
      p.sort = sort.key
      p.dir = sort.dir
    }
    return p
  }, [filters, page, sort, config])

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await api.get(config.endpoint, { params })
      setData(r.data)
      setListError('')
    } catch (err) {
      setListError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [config, params])

  useEffect(() => {
    load()
  }, [load])

  const canRequest = user.role === WA || user.role === PH
  const loadRequests = useCallback(async () => {
    if (!canRequest) return
    try {
      const r = await api.get('/edit-requests/', { params: { scope: 'mine' } })
      const map = {}
      for (const q of r.data) {
        if (q.kind !== config.kind) continue
        if (['menunggu_spv', 'menunggu_pengawas', 'disetujui'].includes(q.status)) map[`${q.kind}:${q.tx_id}:${q.action}`] = q
      }
      setRequests(map)
    } catch {
      /* the list still works; buttons fall back to "Ajukan permohonan" */
    }
  }, [canRequest, config.kind])

  useEffect(() => {
    loadRequests()
  }, [loadRequests, data])

  const submitRequest = async (e) => {
    e.preventDefault()
    setRequestError('')
    if (!requestForm.reason.trim()) {
      setRequestError('Alasan wajib diisi')
      return
    }
    try {
      await api.post('/edit-requests/', { kind: config.kind, tx_id: requestFor.id, action: requestForm.action, reason: requestForm.reason })
      setRequestFor(null)
      setRequestForm({ action: 'edit', reason: '' })
      await loadRequests()
    } catch (err) {
      setRequestError(errorMessage(err))
    }
  }

  // An origin belongs to a region unless its region is empty; the same rule as in the entry form.
  const inRegion = (o, regionId) => !regionId || o.region_id == null || String(o.region_id) === String(regionId)

  const setFilter = (name) => (e) => {
    const next = { ...filters, [name]: e.target.value }
    // Changing the region must not leave behind an origin from another region (it would match nothing).
    if (name === 'region_id' && next.origin_id) {
      const origin = (masters.origins || []).find((o) => String(o.id) === String(next.origin_id))
      if (origin && !inRegion(origin, next.region_id)) next.origin_id = ''
    }
    setFilters(next)
    setPage(1)
  }

  // Starts on an action that has no open request yet, so the pre-selected choice is never a disabled one.
  const openRequest = (row) => {
    const taken = (a) => Boolean(requests[`${config.kind}:${row.id}:${a}`])
    setRequestForm({ action: taken('edit') && !taken('delete') ? 'delete' : 'edit', reason: '' })
    setRequestFor(row)
    setRequestError('')
  }

  const changeSort = (next) => {
    setSort(next)
    setPage(1)
  }

  const openNew = () => {
    setEditingId(null)
    setEditingRow(null)
    setForm(config.empty())
    setFormError(null)
  }
  const openEdit = (row) => {
    setEditingId(row.id)
    setEditingRow(row)
    setForm(config.toForm(row))
    setFormError(null)
  }
  const close = () => {
    setForm(null)
    setEditingId(null)
    setEditingRow(null)
    setFormError(null)
  }

  const save = async (e) => {
    e.preventDefault()
    setBusy(true)
    setFormError(null)
    try {
      const body = config.toBody(form)
      // The form shows minutes only. A time the operator did not touch keeps its original seconds,
      // otherwise saving a note change would silently rewrite the time (and the audit diff).
      if (editingRow) {
        for (const k of ['time_in', 'time_out']) if (editingRow[k] && form[k] === fromApiTime(editingRow[k])) body[k] = editingRow[k]
      }
      if (editingId) await api.put(`${config.endpoint}${editingId}`, body)
      else await api.post(config.endpoint, body)
      close()
      await load()
    } catch (err) {
      setFormError({ field: errorField(err), message: errorMessage(err) })
    } finally {
      setBusy(false)
    }
  }

  const remove = async (row) => {
    if (!window.confirm(`Hapus transaksi ${row.plate_no}? Penghapusan tercatat di audit log.`)) return
    try {
      await api.delete(`${config.endpoint}${row.id}`)
      await load()
    } catch (err) {
      setListError(errorMessage(err))
    }
  }

  // Exports follow the filters on screen (all pages, not just the one shown).
  const [exporting, setExporting] = useState(false)
  const exportFile = async () => {
    setExporting(true)
    try {
      const { page: _p, page_size: _s, ...filterParams } = params
      await downloadExport(`${config.endpoint}export`, filterParams, `${config.exportName}.xlsx`)
      setListError('')
    } catch (err) {
      setListError(errorMessage(err))
    } finally {
      setExporting(false)
    }
  }

  const verify = async (row, status) => {
    try {
      await api.patch(`${config.endpoint}${row.id}/verification`, { status })
      await load()
    } catch (err) {
      setListError(errorMessage(err))
    }
  }

  return (
    <section className="page wide">
      <div className="page-head">
        <h1>{config.title}</h1>
        <div className="row">
          {canVerify && (
            <Link className="btn-link" to={`/pengaturan/impor?kind=${config.importKind}`}>
              Impor Excel
            </Link>
          )}
          <button type="button" className="btn-secondary" onClick={exportFile} disabled={exporting}>
            {exporting ? 'Menyiapkan...' : 'Ekspor Excel'}
          </button>
          <button type="button" onClick={openNew} disabled={Boolean(form)}>
            Tambah transaksi
          </button>
        </div>
      </div>

      {(listError || mastersError) && (
        <p className="error" role="alert">
          {listError || mastersError}
        </p>
      )}

      {form && (
        <div ref={scrollIntoViewOnce}>
          <TxForm
            config={config}
            form={form}
            masters={masters}
            onChange={(name, value) => {
              setForm((f) => ({ ...f, [name]: value }))
              setFormError(null)
            }}
            onSubmit={save}
            onCancel={close}
            busy={busy}
            error={formError}
            editing={Boolean(editingId)}
          />
        </div>
      )}

      <div className="card filters" role="search" aria-label="Filter">
        <label>
          Dari tanggal
          <input type="date" value={filters.date_from} onChange={setFilter('date_from')} aria-label="Dari tanggal" />
        </label>
        <label>
          Sampai tanggal
          <input type="date" value={filters.date_to} onChange={setFilter('date_to')} aria-label="Sampai tanggal" />
        </label>
        <label>
          Shift
          <select value={filters.shift} onChange={setFilter('shift')} aria-label="Shift">
            <option value="">Semua</option>
            {SHIFTS.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </label>
        {config.filters.map((f) => (
          <label key={f.name}>
            {f.label}
            <select value={filters[f.name]} onChange={setFilter(f.name)} aria-label={f.label}>
              <option value="">Semua</option>
              {(masters[f.master] || []).filter(f.where || (() => true)).filter((m) => !f.dependsOnRegion || inRegion(m, filters.region_id)).map((m) => (
                <option key={m.id} value={m.id}>
                  {m.name}
                  {m.is_active === false ? ' (nonaktif)' : ''}
                </option>
              ))}
            </select>
          </label>
        ))}
        <label>
          Verifikasi
          <select value={filters.status} onChange={setFilter('status')} aria-label="Verifikasi">
            <option value="">Semua</option>
            {VERIFICATION.map((v) => (
              <option key={v.value} value={v.value}>
                {v.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          {config.searchLabel}
          <input value={filters.q} onChange={setFilter('q')} aria-label={config.searchLabel} />
        </label>
        <button type="button" className="btn-secondary" onClick={() => { setFilters({ ...filters, ...Object.fromEntries(Object.keys(filters).map((k) => [k, ''])) }); setPage(1) }}>
          Reset
        </button>
      </div>

      <p className="summary" aria-live="polite">
        {data.summary.count} transaksi, total netto <strong>{formatTon(data.summary.net_kg)} ton</strong> ({formatKg(data.summary.net_kg)} kg)
      </p>

      {historyFor && (
        <div ref={scrollIntoViewOnce}>
            <HistoryPanel endpoint={config.endpoint} row={historyFor} onClose={() => setHistoryFor(null)} />
        </div>
      )}
      {requestFor && (
        <div ref={scrollIntoViewOnce}>
          <form className="card tx-form" noValidate onSubmit={submitRequest} aria-label="Permohonan edit">
            <h2>Ajukan permohonan untuk {requestFor.plate_no}</h2>
            <p className="muted">Data ini di luar batas waktu Anda. Permohonan diputuskan {user.role === WA ? 'SPV lalu Pengawas' : 'Pengawas'}; bila disetujui, Anda dapat melakukannya satu kali dalam 24 jam.</p>
            <div className="fields">
              <label className="field">
                Yang diajukan
                <select value={requestForm.action} onChange={(e) => setRequestForm({ ...requestForm, action: e.target.value })}>
                  <option value="edit" disabled={Boolean(requests[`${config.kind}:${requestFor.id}:edit`])}>Mengubah data</option>
                  <option value="delete" disabled={Boolean(requests[`${config.kind}:${requestFor.id}:delete`])}>Menghapus data</option>
                </select>
              </label>
              <label className="field">
                Alasan
                <textarea aria-required maxLength={255} rows={3} value={requestForm.reason} onChange={(e) => setRequestForm({ ...requestForm, reason: e.target.value })} />
              </label>
            </div>
            {requestError && <p className="error" role="alert">{requestError}</p>}
            <div className="actions">
              <button type="submit">Kirim permohonan</button>
              <button type="button" className="btn-secondary" onClick={() => setRequestFor(null)}>Batal</button>
            </div>
          </form>
        </div>
      )}
      {loading ? (
        <p className="muted">Memuat...</p>
      ) : data.items.length === 0 ? (
        <p className="muted">Belum ada transaksi untuk filter ini.</p>
      ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                {config.columns.map((c) =>
                  c.sortable ? (
                    <SortHeader key={c.key} label={c.label} sortKey={c.key} sort={sort} onSort={changeSort} className={c.num ? 'num' : ''} />
                  ) : (
                    <th key={c.key} className={c.num ? 'num' : ''}>
                      {c.label}
                    </th>
                  ),
                )}
                <th>Verifikasi</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {data.items.map((row) => {
                let decision = editDecision(user.role, row.tx_date, today)
                const grantEdit = requests[`${config.kind}:${row.id}:edit`]
                const grantDelete = requests[`${config.kind}:${row.id}:delete`]
                const canUseEdit = decision !== 'allowed' && grantEdit?.status === 'disetujui'
                const canUseDelete = decision !== 'allowed' && grantDelete?.status === 'disetujui'
                const pending = [grantEdit, grantDelete].filter((g) => g && g.status !== 'disetujui')
                return (
                  <tr key={row.id}>
                    {config.columns.map((c) => (
                      <td key={c.key} className={c.num ? 'num' : ''}>
                        {c.render(row)}
                      </td>
                    ))}
                    <td>
                      {canVerify ? (
                        <select value={row.verification_status} onChange={(e) => verify(row, e.target.value)} aria-label={`Verifikasi ${row.plate_no}`}>
                          {VERIFICATION.map((v) => (
                            <option key={v.value} value={v.value}>
                              {v.label}
                            </option>
                          ))}
                        </select>
                      ) : (
                        VERIFICATION.find((v) => v.value === row.verification_status)?.label
                      )}
                    </td>
                    <td className="actions">
                      {decision !== 'forbidden' && decision !== 'beyond_limit' && (
                        <button type="button" className="btn-secondary" onClick={() => setHistoryFor(row)}>
                          Riwayat
                        </button>
                      )}
                      {decision === 'allowed' && (
                        <>
                          <button type="button" className="btn-secondary" onClick={() => openEdit(row)}>
                            Ubah
                          </button>
                          <button type="button" className="btn-secondary danger" onClick={() => remove(row)}>
                            Hapus
                          </button>
                        </>
                      )}
                      {canUseEdit && (
                        <button type="button" className="btn-secondary" onClick={() => openEdit(row)} title={`Izin berlaku sampai ${formatDateTime(grantEdit.expires_at)}, sekali pakai`}>
                          Ubah (izin disetujui)
                        </button>
                      )}
                      {canUseDelete && (
                        <button type="button" className="btn-secondary danger" onClick={() => remove(row)} title={`Izin berlaku sampai ${formatDateTime(grantDelete.expires_at)}, sekali pakai`}>
                          Hapus (izin disetujui)
                        </button>
                      )}
                      {decision === 'beyond_limit' && !canUseEdit && !canUseDelete && (
                        <span className="muted" title="Hubungi SPV atau Pengawas">Lewat H+5</span>
                      )}
                      {decision === 'needs_request' && pending.map((g) => (
                        <span key={g.id} className="muted">
                          Menunggu {g.status === 'menunggu_spv' ? 'SPV' : 'Pengawas'}: {g.action === 'edit' ? 'ubah' : 'hapus'}
                        </span>
                      ))}
                      {decision === 'needs_request' && canRequest && !(canUseEdit && canUseDelete) && pending.length < 2 && (
                        <button type="button" className="btn-secondary" onClick={() => openRequest(row)}>
                          Ajukan permohonan
                        </button>
                      )}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <Pagination page={page} pageSize={PAGE_SIZE} total={data.total} onChange={setPage} />
    </section>
  )
}
