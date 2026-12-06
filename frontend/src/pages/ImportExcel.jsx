import { useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, errorMessage } from '../api.js'
import { useMasters } from '../hooks/useMasters.js'
import { formatKg } from '../format.js'
import { formatDate, formatDateTime } from '../time.js'

const KINDS = [
  { value: 'receipts', label: 'Penerimaan Sampah', sheet: 'Penerimaan' },
  { value: 'outputs', label: 'Produksi dan Pengiriman', sheet: 'Hasil Produksi & Pengiriman' },
]

// Which master list each "unknown value" field maps to, and whether the field may be left empty.
const FIELDS = {
  category: { label: 'Jenis_Produk', required: true },
  vehicle_type: { label: 'Jenis Kendaraan', master: 'vehicle-types' },
  region: { label: 'Wilayah Kota', master: 'regions' },
  origin: { label: 'Kecamatan', master: 'origins' },
  location: { label: 'Lokasi Tujuan', master: 'locations' },
  driver: { label: 'Pengemudi', master: 'drivers' },
  line: { label: 'Line', master: 'production-lines' },
}

const STATUS_LABEL = { ok: 'Siap', problem: 'Masalah', duplicate: 'Sudah ada' }

// Saves an API response body (text) as a downloaded file.
function download(text, filename, type) {
  const url = URL.createObjectURL(new Blob([text], { type }))
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  URL.revokeObjectURL(url)
}

export default function ImportExcel() {
  const [params] = useSearchParams()
  const [kind, setKind] = useState(KINDS.some((k) => k.value === params.get('kind')) ? params.get('kind') : 'receipts')
  const [file, setFile] = useState(null)
  const [batch, setBatch] = useState(null) // the latest evaluation response
  const [mapping, setMapping] = useState({})
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [done, setDone] = useState(null)
  const [previous, setPrevious] = useState([]) // earlier imports of the same file name or content
  const [confirming, setConfirming] = useState(false)
  const [history, setHistory] = useState([])
  const fileInput = useRef(null)

  const categorySlug = kind === 'receipts' ? 'receipt-categories' : 'output-categories'
  const { masters } = useMasters([categorySlug, 'vehicle-types', 'regions', 'origins', 'locations', 'drivers', 'production-lines'])

  const loadHistory = useCallback(async () => {
    try {
      setHistory((await api.get('/imports/')).data)
    } catch {
      /* the history is a convenience; the import itself still works */
    }
  }, [])
  useEffect(() => {
    loadHistory()
  }, [loadHistory])

  const reset = () => {
    setFile(null)
    setBatch(null)
    setMapping({})
    setPrevious([])
    setConfirming(false)
    setError('')
    if (fileInput.current) fileInput.current.value = ''
  }

  const upload = async (e) => {
    e.preventDefault()
    if (!file) return
    setBusy(true)
    setError('')
    setDone(null)
    try {
      const body = new FormData()
      body.append('kind', kind)
      body.append('file', file)
      const r = await api.post('/imports/', body)
      setBatch(r.data)
      setPrevious(r.data.previous_imports || [])
      setConfirming(false)
      setMapping({})
    } catch (err) {
      setBatch(null)
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  // Re-checks the file whenever the admin changes how an unknown value is mapped.
  const remap = async (field, key, value) => {
    const next = { ...mapping, [field]: { ...(mapping[field] || {}) } }
    if (value === undefined) delete next[field][key]
    else next[field][key] = value
    setMapping(next)
    setError('')
    try {
      const r = await api.post(`/imports/${batch.batch.id}/evaluate`, { mapping: next })
      setBatch(r.data)
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  const confirm = async () => {
    setBusy(true)
    setError('')
    try {
      const r = await api.post(`/imports/${batch.batch.id}/confirm`, { mapping })
      setDone(r.data.batch)
      reset()
      loadHistory()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const cancel = async () => {
    try {
      await api.post(`/imports/${batch.batch.id}/cancel`)
    } catch {
      /* a stale preview is cleaned up by the server anyway */
    }
    reset()
  }

  const downloadProblems = async () => {
    try {
      const r = await api.post(`/imports/${batch.batch.id}/problems`, { mapping }, { responseType: 'text' })
      download(r.data, `masalah-impor-${batch.batch.id}.csv`, 'text/csv;charset=utf-8')
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  const unknownOptions = (field) => {
    if (field === 'category') return masters[categorySlug] || []
    const list = masters[FIELDS[field].master] || []
    // BLACKLIST is never imported, so it is no valid match for an unknown origin.
    return field === 'origin' ? list.filter((o) => o.kind !== 'blacklist') : list
  }
  // Why nothing can be imported: the distinct reasons of the rows that were refused.
  const refusals = batch ? [...new Set(batch.problems.flatMap((row) => row.problems.filter((p) => !p.warning).map((p) => p.message)))] : []
  const previousRows = previous.reduce((n, p) => n + p.imported_rows, 0)
  const sum = batch?.summary
  const required = (field) => field === 'category' || (field === 'location' && kind === 'outputs')

  return (
    <section className="page wide">
      <h1>Impor Excel</h1>
      <p className="muted">
        Unggah template Excel client (.xlsx). Data diperiksa dulu dan <strong>belum disimpan</strong> sampai Anda menekan Impor. Baris bermasalah dan yang sudah ada
        dilewati; nilai netto, durasi, dan shift dihitung ulang oleh sistem.
      </p>

      {done && (
        <p className="ok" role="status">
          Selesai: {done.imported_rows} baris diimpor, {done.skipped_rows} dilewati ({done.filename}).
        </p>
      )}

      <form className="card inline-form" onSubmit={upload}>
        <label>
          Jenis data
          <select value={kind} onChange={(e) => { setKind(e.target.value); reset() }} aria-label="Jenis data">
            {KINDS.map((k) => (
              <option key={k.value} value={k.value}>
                {k.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          File Excel (sheet &quot;{KINDS.find((k) => k.value === kind).sheet}&quot;)
          <input ref={fileInput} type="file" accept=".xlsx" onChange={(e) => setFile(e.target.files[0] || null)} aria-label="File Excel" />
        </label>
        <button type="submit" disabled={!file || busy}>
          Periksa file
        </button>
      </form>

      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}

      {batch && (
        <>
          {previous.length > 0 && (
            <div className="warning" role="status">
              <strong>
                File ini pernah diimpor {previous.length} kali, total {previousRows} baris sudah masuk sebelumnya.
              </strong>
              <ul>
                {previous.map((p) => (
                  <li key={p.id}>
                    {formatDateTime(p.confirmed_at)}: {p.filename} ({p.same_content ? 'isi sama' : 'nama sama, isi berbeda'}) - {p.imported_rows} baris masuk, {p.skipped_rows} dilewati
                  </li>
                ))}
              </ul>
              Baris yang sudah ada akan dilewati, jadi data tidak ganda.
            </div>
          )}
          {sum.blacklist > 0 && (
            <p className="warning" role="status">
              {sum.blacklist} baris dengan asal BLACKLIST tidak akan diimpor.
            </p>
          )}

          <div className="card" aria-label="Ringkasan">
            <h2>{batch.batch.filename}</h2>
            <div className="stats">
              <span>
                Total baris <strong>{sum.total}</strong>
              </span>
              <span className="good">
                Siap diimpor <strong>{sum.ok}</strong>
              </span>
              <span className={sum.problem ? 'bad' : ''}>
                Bermasalah <strong>{sum.problem}</strong>
              </span>
              <span>
                Sudah ada <strong>{sum.duplicate}</strong>
              </span>
              <span>
                Dengan peringatan <strong>{sum.warnings}</strong>
              </span>
            </div>
          </div>

          {batch.unknown.length > 0 && (
            <div className="card" aria-label="Nilai tidak dikenal">
              <h2>Nilai yang tidak dikenal</h2>
              <p className="muted">Pilih padanan di master data, atau biarkan kosong bila bukan wajib. Baris dengan nilai yang belum dipetakan tidak diimpor.</p>
              <table className="table">
                <thead>
                  <tr>
                    <th>Kolom</th>
                    <th>Nilai di file</th>
                    <th className="num">Baris</th>
                    <th>Padanan</th>
                  </tr>
                </thead>
                <tbody>
                  {batch.unknown.map((u) => {
                    const chosen = mapping[u.field]?.[u.key]
                    const value = chosen === undefined ? '__none' : chosen === null ? '__empty' : String(chosen)
                    return (
                      <tr key={`${u.field}-${u.key}`}>
                        <td>{FIELDS[u.field].label}</td>
                        <td>{u.value}</td>
                        <td className="num">{u.count}</td>
                        <td>
                          <select
                            aria-label={`Padanan untuk ${u.value}`}
                            value={value}
                            onChange={(e) => {
                              const v = e.target.value
                              remap(u.field, u.key, v === '__none' ? undefined : v === '__empty' ? null : Number(v))
                            }}
                          >
                            <option value="__none">(belum dipetakan)</option>
                            {!required(u.field) && <option value="__empty">(kosongkan kolom ini)</option>}
                            {unknownOptions(u.field).map((o) => (
                              <option key={o.id} value={o.id}>
                                {o.name}
                              </option>
                            ))}
                          </select>
                        </td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
          )}

          {batch.problems.length > 0 && (
            <div className="card" aria-label="Masalah">
              <div className="page-head">
                <h2>Baris yang perlu perhatian</h2>
                <button type="button" className="btn-secondary" onClick={downloadProblems}>
                  Unduh laporan (CSV)
                </button>
              </div>
              <table className="table">
                <thead>
                  <tr>
                    <th>Baris</th>
                    <th>Status</th>
                    <th>Kolom</th>
                    <th>Keterangan</th>
                  </tr>
                </thead>
                <tbody>
                  {batch.problems.flatMap((row) =>
                    row.problems.map((p, i) => (
                      <tr key={`${row.row_no}-${i}`} className={p.warning ? 'warn' : ''}>
                        <td>{row.row_no}</td>
                        <td>{p.warning ? 'Peringatan' : STATUS_LABEL[row.status]}</td>
                        <td>{p.column}</td>
                        <td>{p.message}</td>
                      </tr>
                    )),
                  )}
                </tbody>
              </table>
              {batch.problems_truncated && <p className="muted">Hanya 200 baris pertama yang ditampilkan; unduh laporan untuk daftar lengkap.</p>}
            </div>
          )}

          {batch.sample.length > 0 && (
            <div className="card" aria-label="Contoh baris">
              <h2>Contoh baris yang akan diimpor</h2>
              <table className="table">
                <thead>
                  <tr>
                    <th>Baris</th>
                    <th>Tanggal</th>
                    <th>Masuk</th>
                    <th>Plat</th>
                    <th>Kategori</th>
                    <th>Asal / Tujuan</th>
                    <th className="num">Netto (kg)</th>
                  </tr>
                </thead>
                <tbody>
                  {batch.sample.map((s) => (
                    <tr key={s.row_no}>
                      <td>{s.row_no}</td>
                      <td>{formatDate(s.date)}</td>
                      <td>{s.time_in}</td>
                      <td>{s.plate_no}</td>
                      <td>{s.category}</td>
                      <td>{s.place || '-'}</td>
                      <td className="num">{formatKg(s.net_kg)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {confirming && (
            <div className="warning" role="alertdialog" aria-label="Konfirmasi impor ulang">
              <strong>File dengan nama yang sama sudah pernah diimpor ({previousRows} baris masuk sebelumnya). Lanjutkan impor {sum.ok} baris?</strong>
              <div className="row" style={{ marginTop: 8 }}>
                <button type="button" onClick={confirm} disabled={busy}>
                  Ya, lanjutkan impor
                </button>
                <button type="button" className="btn-secondary" onClick={() => setConfirming(false)}>
                  Kembali
                </button>
              </div>
            </div>
          )}
          <div className="row" style={{ marginTop: 16 }}>
            <button type="button" onClick={() => (previous.length > 0 ? setConfirming(true) : confirm())} disabled={busy || sum.ok === 0 || confirming}>
              Impor {sum.ok} baris
            </button>
            <button type="button" className="btn-secondary" onClick={cancel}>
              Batal
            </button>
          </div>
          {sum.ok === 0 && (
            <div className="error" role="alert">
              <strong>Tidak ada baris yang bisa diimpor.</strong>
              {refusals.length > 0 ? (
                <ul>
                  {refusals.slice(0, 5).map((m) => (
                    <li key={m}>{m}</li>
                  ))}
                  {refusals.length > 5 && <li>dan {refusals.length - 5} alasan lain (lihat tabel di atas)</li>}
                </ul>
              ) : (
                sum.duplicate > 0 && <p>Semua baris sudah ada di sistem.</p>
              )}
            </div>
          )}
        </>
      )}

      <h2 style={{ marginTop: 32 }}>Riwayat impor</h2>
      {history.length === 0 ? (
        <p className="muted">Belum ada impor.</p>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th>Waktu</th>
              <th>File</th>
              <th>Jenis</th>
              <th className="num">Diimpor</th>
              <th className="num">Dilewati</th>
              <th>Oleh</th>
            </tr>
          </thead>
          <tbody>
            {history.map((h) => (
              <tr key={h.id}>
                <td>{formatDateTime(h.confirmed_at || h.created_at)}</td>
                <td>{h.filename}</td>
                <td>{KINDS.find((k) => k.value === h.kind)?.label}</td>
                <td className="num">{h.imported_rows}</td>
                <td className="num">{h.skipped_rows}</td>
                <td>{h.created_by_name}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
