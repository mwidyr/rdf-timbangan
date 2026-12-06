import { useCallback, useEffect, useState } from 'react'
import { api, errorField, errorMessage } from '../api.js'
import { todayJakarta } from '../time.js'

// Tonnage targets are typed in tons and stored in kg; everything else is stored as typed.
const FIELDS = [
  { key: 'waste_in_kg', label: 'Sampah masuk per bulan (ton)', ton: true, max: 100000000 },
  { key: 'rdf_produced_kg', label: 'RDF diproduksi per bulan (ton)', ton: true, max: 100000000 },
  { key: 'rdf_delivered_kg', label: 'RDF terkirim per bulan (ton)', ton: true, max: 100000000 },
  { key: 'operating_days', label: 'Hari operasi per bulan', int: true, max: 31 },
  { key: 'daily_rdf_msw_kg', label: 'Target produksi RDF MSW per hari (ton)', ton: true, max: 100000000 },
  { key: 'daily_rdf_lfw_kg', label: 'Target produksi RDF LFW per hari (ton)', ton: true, max: 100000000 },
  { key: 'daily_trips', label: 'Target ritase per hari', int: true, max: 100000 },
  { key: 'daily_vehicles', label: 'Target kendaraan masuk per hari', int: true, max: 100000 },
  { key: 'efficiency_pct', label: 'Target efisiensi (%)', step: '0.01', max: 100 },
]

const toForm = (t) => Object.fromEntries(FIELDS.map((f) => [f.key, t[f.key] == null ? '' : String(f.ton ? t[f.key] / 1000 : t[f.key])]))
const toBody = (form) =>
  Object.fromEntries(FIELDS.map((f) => {
    const raw = form[f.key]
    if (raw === '') return [f.key, null]
    const n = Number(raw)
    return [f.key, f.ton ? Math.round(n * 1000) : n]
  }))

// Pengaturan -> Target: one set of targets per month. Empty means "not set"; the dashboard then
// shows "target belum diatur" instead of 0%.
export default function Targets() {
  const [month, setMonth] = useState(todayJakarta().slice(0, 7))
  const [form, setForm] = useState(null)
  const [error, setError] = useState('')
  const [fieldName, setFieldName] = useState('')
  const [saved, setSaved] = useState('')

  const load = useCallback(async () => {
    setSaved('')
    try {
      const r = await api.get(`/targets/${month}/`)
      setForm(toForm(r.data.targets))
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    }
  }, [month])

  useEffect(() => {
    load()
  }, [load])

  const save = async (e) => {
    e.preventDefault()
    setSaved('')
    setFieldName('')
    try {
      await api.put(`/targets/${month}/`, toBody(form))
      setError('')
      setSaved('Target tersimpan.')
    } catch (err) {
      setError(errorMessage(err))
      setFieldName(errorField(err) || '')
    }
  }

  return (
    <section className="page">
      <h1>Target</h1>
      <p className="muted">Target diisi per bulan. Kosongkan kolom bila belum ada target. Untuk periode yang tidak penuh sebulan, target bulanan dihitung sebanding jumlah harinya; target harian dikali jumlah hari.</p>
      <label className="field">
        Bulan
        <input type="month" aria-label="Bulan" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} />
      </label>
      {form && (
        <form className="card tx-form" onSubmit={save} aria-label="Target bulanan">
          <div className="fields">
            {FIELDS.map((f) => (
              <label key={f.key} className={'field' + (fieldName === f.key ? ' has-error' : '')}>
                {f.label}
                <input
                  type="number" min="0" max={f.max} step={f.step || (f.int ? '1' : '0.001')} value={form[f.key]}
                  onChange={(e) => setForm({ ...form, [f.key]: e.target.value })}
                />
              </label>
            ))}
          </div>
          {error && <p className="error" role="alert">{error}</p>}
          {saved && <p className="ok" role="status">{saved}</p>}
          <button type="submit">Simpan target</button>
        </form>
      )}
      {!form && error && <p className="error" role="alert">{error}</p>}
    </section>
  )
}
