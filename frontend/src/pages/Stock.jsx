import { useCallback, useEffect, useState } from 'react'
import { api, errorField, errorMessage } from '../api.js'
import { useAuth } from '../auth.jsx'
import { formatKg, formatTon } from '../format.js'
import { useMasters } from '../hooks/useMasters.js'
import { formatDate, todayJakarta } from '../time.js'

// Stok: stock per storage location on a date, and (supervisors) the opening balances it starts from.
export default function Stock() {
  const { user } = useAuth()
  const supervisor = user.role === 'plant_manager' || user.role === 'plant_head'
  const [date, setDate] = useState(todayJakarta())
  const [data, setData] = useState(null)
  const [openings, setOpenings] = useState([])
  const [error, setError] = useState('')
  const [form, setForm] = useState({ location_id: '', as_of_date: todayJakarta(), balance_kg: '', note: '' })
  const [formError, setFormError] = useState({ field: '', message: '' })
  const [saved, setSaved] = useState('')
  const { masters } = useMasters(['locations'])
  const storages = masters.locations.filter((l) => l.is_storage && l.is_active)

  const load = useCallback(async () => {
    try {
      const calls = [api.get('/stock', { params: { date } })]
      if (supervisor) calls.push(api.get('/stock/openings/'))
      const [stock, ops] = await Promise.all(calls)
      setData(stock.data)
      if (ops) setOpenings(ops.data)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    }
  }, [date, supervisor])

  useEffect(() => {
    load()
  }, [load])

  const save = async (e) => {
    e.preventDefault()
    setSaved('')
    setFormError({ field: '', message: '' })
    try {
      await api.put('/stock/openings/', {
        location_id: Number(form.location_id), as_of_date: form.as_of_date, balance_kg: Math.round(Number(form.balance_kg) * 1000), note: form.note,
      })
      setSaved('Saldo awal tersimpan.')
      setForm({ ...form, balance_kg: '', note: '' })
      load()
    } catch (err) {
      setFormError({ field: errorField(err) || '', message: errorMessage(err) })
    }
  }

  return (
    <section className="page wide">
      <h1>Stok</h1>
      <p className="muted">Stok = saldo awal + semua yang masuk ke lokasi sejak saldo awal itu. Pengeluaran dari lokasi belum dikurangkan karena template tidak mencatat lokasi asal.</p>

      <div className="card filters" role="search" aria-label="Filter">
        <label>
          Per tanggal
          <input type="date" value={date} aria-label="Per tanggal" onChange={(e) => e.target.value && setDate(e.target.value)} />
        </label>
      </div>
      {error && <p className="error" role="alert">{error}</p>}

      {data && (
        <div className="card">
          <h2>Stok per lokasi, {formatDate(data.date)}</h2>
          <div className="table-wrap">
            <table className="table" aria-label="Stok per Lokasi">
              <thead>
                <tr>
                  <th>Lokasi</th><th>Saldo awal sejak</th><th className="num">Saldo awal (kg)</th><th className="num">Masuk (kg)</th>
                  <th className="num">Dari pemindahan (kg)</th><th className="num">Ritase masuk</th><th className="num">Stok (kg)</th><th className="num">Stok (ton)</th>
                </tr>
              </thead>
              <tbody>
                {data.items.map((s) => (
                  <tr key={s.location_id}>
                    <td>{s.location}</td>
                    <td>{s.opening_date ? formatDate(s.opening_date) : 'belum diisi'}</td>
                    <td className="num">{formatKg(s.opening_kg)}</td>
                    <td className="num">{formatKg(s.in_kg)}</td>
                    <td className="num">{formatKg(s.moved_in_kg)}</td>
                    <td className="num">{s.in_trips}</td>
                    <td className="num">{formatKg(s.stock_kg)}</td>
                    <td className="num">{formatTon(s.stock_kg)}</td>
                  </tr>
                ))}
              </tbody>
              <tfoot>
                <tr><td colSpan={6}>Total</td><td className="num">{formatKg(data.total_kg)}</td><td className="num">{formatTon(data.total_kg)}</td></tr>
              </tfoot>
            </table>
          </div>
        </div>
      )}

      {supervisor && (
        <>
          <form className="card tx-form" onSubmit={save} aria-label="Saldo awal">
            <h2>Saldo awal</h2>
            <p className="muted">Isi stok fisik sebuah lokasi pada suatu tanggal (awal hari). Perhitungan stok dimulai dari saldo awal terbaru. Mengisi tanggal dan lokasi yang sama akan mengganti nilainya, dan perubahan tercatat di audit log.</p>
            <div className="fields">
              <label className={'field' + (formError.field === 'location_id' ? ' has-error' : '')}>
                Lokasi
                <select required value={form.location_id} onChange={(e) => setForm({ ...form, location_id: e.target.value })}>
                  <option value="">Pilih lokasi</option>
                  {storages.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
                </select>
              </label>
              <label className={'field' + (formError.field === 'as_of_date' ? ' has-error' : '')}>
                Tanggal
                <input type="date" required max={todayJakarta()} value={form.as_of_date} onChange={(e) => setForm({ ...form, as_of_date: e.target.value })} />
              </label>
              <label className={'field' + (formError.field === 'balance_kg' ? ' has-error' : '')}>
                Saldo (ton)
                <input type="number" step="0.001" min="0" required value={form.balance_kg} onChange={(e) => setForm({ ...form, balance_kg: e.target.value })} />
              </label>
              <label className={'field' + (formError.field === 'note' ? ' has-error' : '')}>
                Keterangan
                <input maxLength={255} value={form.note} onChange={(e) => setForm({ ...form, note: e.target.value })} />
              </label>
            </div>
            {formError.message && <p className="error" role="alert">{formError.message}</p>}
            {saved && <p className="ok" role="status">{saved}</p>}
            <button type="submit">Simpan saldo awal</button>
          </form>

          <div className="card">
            <h2>Riwayat saldo awal</h2>
            {openings.length === 0 ? <p className="muted">Belum ada saldo awal.</p> : (
              <table className="table" aria-label="Riwayat saldo awal">
                <thead><tr><th>Tanggal</th><th>Lokasi</th><th className="num">Saldo (ton)</th><th>Keterangan</th><th>Diubah oleh</th></tr></thead>
                <tbody>
                  {openings.map((o) => (
                    <tr key={o.id}><td>{formatDate(o.as_of_date)}</td><td>{o.location}</td><td className="num">{formatTon(o.balance_kg)}</td><td>{o.note}</td><td>{o.updated_by}</td></tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </>
      )}
    </section>
  )
}
