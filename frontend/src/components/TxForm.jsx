import { useState } from 'react'
import SearchSelect from './SearchSelect.jsx'
import { previewDerived } from '../derive.js'
import { formatKg } from '../format.js'
import { formatDate } from '../time.js'

function Field({ field, value, masters, form, onChange, error }) {
  const label = field.label + (field.required ? ' *' : '')
  const common = { id: field.name, 'aria-label': field.label, 'aria-invalid': Boolean(error) }
  let input
  if (field.type === 'select') {
    let options = masters[field.master] || []
    if (field.where) options = options.filter(field.where)
    // A deactivated entry stays out of new choices, but the one a saved record already uses must
    // stay visible (marked) so the form does not look empty and the value is not lost silently.
    options = options
      .filter((o) => o.is_active !== false || String(o.id) === String(value))
      .map((o) => (o.is_active === false ? { ...o, name: `${o.name} (nonaktif)` } : o))
    // The origin list narrows to the chosen region (origins without a region always stay available).
    if (field.dependsOnRegion && form.region_id) {
      options = options.filter((o) => o.region_id == null || String(o.region_id) === String(form.region_id))
    }
    input = (
      <SearchSelect
        id={field.name}
        label={field.label}
        options={options}
        value={value}
        onChange={(v) => onChange(field.name, v)}
        required={field.required}
        invalid={Boolean(error)}
      />
    )
  } else if (field.type === 'textarea') {
    input = <textarea {...common} rows={2} maxLength={field.maxLength} value={value} onChange={(e) => onChange(field.name, e.target.value)} />
  } else {
    const type = field.type === 'datetime' ? 'datetime-local' : field.type === 'number' ? 'number' : 'text'
    input = (
      <input
        {...common}
        type={type}
        value={value}
        aria-required={field.required || undefined}
        maxLength={field.maxLength}
        // Entry cannot be later than exit and exit cannot be earlier than entry (the picker greys them out).
        min={field.type === 'number' ? 1 : field.name === 'time_out' && form.time_in ? form.time_in : undefined}
        max={field.name === 'time_in' && form.time_out ? form.time_out : undefined}
        step={field.type === 'number' ? 1 : undefined}
        onChange={(e) => onChange(field.name, e.target.value)}
      />
    )
  }
  return (
    <label className={'field' + (error ? ' has-error' : '')}>
      {label}
      {input}
      {error && <span className="field-error">{error}</span>}
    </label>
  )
}

// The form for one transaction. The grey box shows what the server will compute (net weight,
// duration, shift); it is a preview only and is never sent.
export default function TxForm({ config, form, masters, onChange, onSubmit, onCancel, busy, error, editing }) {
  const derived = previewDerived(config.kind, form.time_in, form.time_out, form.weight_in_kg, form.weight_out_kg)
  const [missing, setMissing] = useState({})
  const fieldError = (name) => missing[name] || (error?.field === name ? error.message : '')
  // A server error that points at a field the form does not show has to be shown below instead.
  const errorShownInField = error?.field && config.fields.some((f) => f.name === error.field)

  // When the origin is picked, its region is filled in so the two never disagree.
  const handleChange = (name, value) => {
    onChange(name, value)
    if (missing[name]) setMissing(({ [name]: _gone, ...rest }) => rest)
    if (name === 'origin_id' && value) {
      const origin = (masters.origins || []).find((o) => String(o.id) === String(value))
      if (origin?.region_id) onChange('region_id', String(origin.region_id))
    }
  }

  // The browser's own "Please fill out this field" tooltip is English, so required fields are
  // checked here with Indonesian messages (the server still validates everything).
  const submit = (e) => {
    const blank = {}
    for (const f of config.fields) if (f.required && String(form[f.name] ?? '').trim() === '') blank[f.name] = `${f.label} wajib diisi`
    setMissing(blank)
    if (Object.keys(blank).length > 0) {
      e.preventDefault()
      return
    }
    onSubmit(e)
  }

  return (
    <form className="card tx-form" noValidate onSubmit={submit} aria-label={editing ? 'Ubah transaksi' : 'Tambah transaksi'}>
      <h2>{editing ? 'Ubah transaksi' : 'Tambah transaksi'}</h2>
      <div className="fields">
        {config.fields.map((f) => (
          <Field key={f.name} field={f} value={form[f.name]} masters={masters} form={form} onChange={handleChange} error={fieldError(f.name)} />
        ))}
      </div>

      <div className="derived" aria-label="Dihitung otomatis">
        <span>
          Netto: <strong>{derived.netKg != null ? `${formatKg(derived.netKg)} kg` : '-'}</strong>
        </span>
        <span>
          Durasi: <strong>{derived.durationMin != null ? `${derived.durationMin} menit` : '-'}</strong>
        </span>
        <span>
          Shift: <strong>{derived.shift ?? '-'}</strong>
        </span>
        <span>
          Tanggal: <strong>{derived.date ? formatDate(derived.date) : '-'}</strong>
        </span>
        <span className="muted">dihitung otomatis oleh sistem</span>
      </div>
      {derived.error && <p className="error">{derived.error}</p>}

      {error && !error.field && (
        <p className="error" role="alert">
          {error.message}
        </p>
      )}
      {error?.field && !errorShownInField && (
        <p className="error" role="alert">
          {error.message}
        </p>
      )}
      <div className="row">
        <button type="submit" disabled={busy || Boolean(derived.error)}>
          {editing ? 'Simpan perubahan' : 'Simpan'}
        </button>
        <button type="button" className="btn-secondary" onClick={onCancel}>
          Batal
        </button>
      </div>
    </form>
  )
}
