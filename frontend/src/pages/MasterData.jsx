import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { KINDS } from '../masterConfig.js'

function emptyDraft(kind) {
  const d = { name: '' }
  for (const e of kind.extras) {
    if (e.type === 'bool') d[e.name] = false
    else if (e.type === 'enum') d[e.name] = e.default
    else d[e.name] = ''
  }
  return d
}

// Turns the form draft into an API body (an empty region select means "no region yet").
function toBody(kind, draft) {
  const body = { name: draft.name }
  for (const e of kind.extras) {
    if (e.type === 'region') body[e.name] = draft[e.name] === '' ? null : Number(draft[e.name])
    else body[e.name] = draft[e.name]
  }
  return body
}

function ExtraInput({ extra, value, regions, onChange, label }) {
  if (extra.type === 'bool') {
    return (
      <label className="check">
        <input type="checkbox" checked={Boolean(value)} onChange={(e) => onChange(e.target.checked)} aria-label={label} />
        {extra.label}
      </label>
    )
  }
  const options = extra.type === 'region' ? regions.map((r) => ({ value: r.id, label: r.name })) : extra.options
  return (
    <label>
      {extra.label}
      <select value={value ?? ''} onChange={(e) => onChange(e.target.value)} aria-label={label}>
        {extra.type === 'region' && <option value="">(belum ada wilayah)</option>}
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </label>
  )
}

export default function MasterData() {
  const [slug, setSlug] = useState(KINDS[0].slug)
  const kind = KINDS.find((k) => k.slug === slug)
  const [rows, setRows] = useState([])
  const [regions, setRegions] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [showInactive, setShowInactive] = useState(false)
  const [draft, setDraft] = useState(emptyDraft(kind))
  const [editing, setEditing] = useState(null) // { id, name }

  const load = useCallback(async () => {
    setLoading(true)
    try {
      const r = await api.get(`/master/${slug}/`, { params: { include_inactive: true } })
      setRows(r.data)
      if (slug === 'origins') {
        const reg = await api.get('/master/regions/')
        setRegions(reg.data)
      }
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [slug])

  useEffect(() => {
    setDraft(emptyDraft(KINDS.find((k) => k.slug === slug)))
    setEditing(null)
    load()
  }, [slug, load])

  const patch = async (row, changes) => {
    setError('')
    try {
      await api.patch(`/master/${slug}/${row.id}`, changes)
      await load()
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  const add = async (e) => {
    e.preventDefault()
    setError('')
    try {
      await api.post(`/master/${slug}/`, toBody(kind, draft))
      setDraft(emptyDraft(kind))
      await load()
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  const saveName = async (e) => {
    e.preventDefault()
    await patch({ id: editing.id }, { name: editing.name })
    setEditing(null)
  }

  const shown = showInactive ? rows : rows.filter((r) => r.is_active)

  return (
    <section className="page">
      <h1>Master Data</h1>
      <div className="tabs" role="tablist" aria-label="Jenis master data">
        {KINDS.map((k) => (
          <button key={k.slug} role="tab" aria-selected={k.slug === slug} className={'tab' + (k.slug === slug ? ' active' : '')} onClick={() => setSlug(k.slug)}>
            {k.label}
          </button>
        ))}
      </div>

      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}

      <form className="card inline-form" onSubmit={add}>
        <label>
          Nama baru
          <input value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} required maxLength={100} />
        </label>
        {kind.extras.map((x) => (
          <ExtraInput key={x.name} extra={x} value={draft[x.name]} regions={regions} onChange={(v) => setDraft({ ...draft, [x.name]: v })} label={`${x.label} (baru)`} />
        ))}
        <button type="submit">Tambah</button>
      </form>

      <label className="check" style={{ margin: '12px 0' }}>
        <input type="checkbox" checked={showInactive} onChange={(e) => setShowInactive(e.target.checked)} />
        Tampilkan yang nonaktif
      </label>

      {loading ? (
        <p className="muted">Memuat...</p>
      ) : shown.length === 0 ? (
        <p className="muted">Belum ada data.</p>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th>Nama</th>
              {kind.extras.map((x) => (
                <th key={x.name}>{x.label}</th>
              ))}
              <th>Status</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {shown.map((row) => (
              <tr key={row.id} className={row.is_active ? '' : 'inactive'}>
                <td>
                  {editing?.id === row.id ? (
                    <form className="row" onSubmit={saveName}>
                      <input value={editing.name} onChange={(e) => setEditing({ ...editing, name: e.target.value })} aria-label="Nama" autoFocus required maxLength={100} />
                      <button type="submit" disabled={editing.name.trim() === row.name}>
                        Simpan
                      </button>
                      <button type="button" className="btn-secondary" onClick={() => setEditing(null)}>
                        Batal
                      </button>
                    </form>
                  ) : (
                    row.name
                  )}
                </td>
                {kind.extras.map((x) => (
                  <td key={x.name}>
                    <ExtraInput
                      extra={{ ...x, label: '' }}
                      value={x.type === 'region' ? row[x.name] ?? '' : row[x.name]}
                      regions={regions}
                      label={`${x.label} ${row.name}`}
                      onChange={(v) => patch(row, { [x.name]: x.type === 'region' ? (v === '' ? null : Number(v)) : v })}
                    />
                  </td>
                ))}
                <td>{row.is_active ? 'Aktif' : 'Nonaktif'}</td>
                <td className="actions">
                  {editing?.id !== row.id && (
                    <>
                      <button type="button" className="btn-secondary" onClick={() => setEditing({ id: row.id, name: row.name })}>
                        Ubah nama
                      </button>
                      <button type="button" className="btn-secondary" onClick={() => patch(row, { is_active: !row.is_active })}>
                        {row.is_active ? 'Nonaktifkan' : 'Aktifkan'}
                      </button>
                    </>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
