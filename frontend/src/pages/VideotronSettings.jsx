import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { formatDateTime } from '../time.js'

const PLANT_LABEL = { msw: 'MSW', lfw: 'LFW', gabungan: 'Gabungan' }
const pathOf = (s) => `/tv/${s.slug}#token=${s.token}`
const linkOf = (s) => `${window.location.origin}${pathOf(s)}`

// Pengaturan -> Layar Videotron (Pengawas only): the link of each screen, a test view, and token
// rotation. Anyone holding a link can watch that screen's read-only summary, so a leaked link is
// replaced by rotating the token.
export default function VideotronSettings() {
  const [items, setItems] = useState([])
  const [error, setError] = useState('')
  const [confirming, setConfirming] = useState('')
  const [notice, setNotice] = useState('')

  const load = useCallback(async () => {
    try {
      const res = await api.get('/tv-screens/')
      setItems(res.data?.items ?? [])
      setError('')
    } catch (err) {
      setError(errorMessage(err, 'Daftar layar tidak dapat dimuat.'))
    }
  }, [])
  useEffect(() => {
    load()
  }, [load])

  async function rotate(slug) {
    try {
      await api.post(`/tv-screens/${slug}/rotate`)
      setConfirming('')
      setNotice('Token diganti. Tautan lama tidak berlaku lagi; pasang tautan baru di perangkat layar.')
      await load()
    } catch (err) {
      setError(errorMessage(err, 'Token tidak dapat diganti.'))
    }
  }

  async function copy(s) {
    try {
      await navigator.clipboard.writeText(linkOf(s))
      setNotice(`Tautan ${s.name} disalin.`)
    } catch {
      setNotice('Salin gagal; salin tautan dari kolom Tautan secara manual.')
    }
  }

  return (
    <section className="page wide">
      <h1>Layar Videotron</h1>
      <p className="muted">Layar 384 x 192 px tanpa login, hanya menampilkan produksi hari ini (bahan baku masuk, proses, hasil akhir). Siapa pun yang memegang tautan dapat melihat layar itu, jadi ganti token bila tautan bocor.</p>
      {error && <p className="error" role="alert">{error}</p>}
      {notice && <p className="info-note" role="status">{notice}</p>}
      <div className="table-wrap">
        <table className="table" aria-label="Layar videotron">
          <thead>
            <tr><th>Layar</th><th>Plant</th><th>Tautan</th><th>Token diganti</th><th /></tr>
          </thead>
          <tbody>
            {items.map((s) => (
              <tr key={s.slug}>
                <td>{s.name}</td>
                <td>{PLANT_LABEL[s.plant]}</td>
                <td><code>{pathOf(s)}</code></td>
                <td>{formatDateTime(s.rotated_at)}</td>
                <td className="actions">
                  <a className="btn-secondary" href={linkOf(s)} target="_blank" rel="noreferrer">Buka tes tampilan</a>
                  <button type="button" className="btn-secondary" onClick={() => copy(s)}>Salin tautan</button>
                  {confirming === s.slug ? (
                    <>
                      <button type="button" className="danger" onClick={() => rotate(s.slug)}>Ya, ganti token</button>
                      <button type="button" className="btn-secondary" onClick={() => setConfirming('')}>Batal</button>
                    </>
                  ) : (
                    <button type="button" className="btn-secondary danger" onClick={() => setConfirming(s.slug)}>Ganti token</button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </section>
  )
}
