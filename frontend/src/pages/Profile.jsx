import PasswordInput from '../components/PasswordInput.jsx'
import { useState } from 'react'
import { api, errorField, errorMessage } from '../api.js'
import { useAuth } from '../auth.jsx'
import { ROLE_LABELS } from '../text.js'

export default function Profile() {
  const { user } = useAuth()
  const [form, setForm] = useState({ current_password: '', new_password: '', confirm: '' })
  const [error, setError] = useState({ field: '', message: '' })
  const [done, setDone] = useState(false)
  const [busy, setBusy] = useState(false)

  // Typing again clears the earlier message: it described the previous attempt, not this one.
  const set = (k) => (e) => {
    setForm({ ...form, [k]: e.target.value })
    setError({ field: '', message: '' })
    setDone(false)
  }

  const submit = async (e) => {
    e.preventDefault()
    setDone(false)
    if (form.new_password !== form.confirm) {
      setError({ field: 'confirm', message: 'Konfirmasi password tidak sama.' })
      return
    }
    setError({ field: '', message: '' })
    setBusy(true)
    try {
      await api.post('/auth/change-password', { current_password: form.current_password, new_password: form.new_password })
      setForm({ current_password: '', new_password: '', confirm: '' })
      setDone(true)
    } catch (err) {
      setError({ field: errorField(err) || '', message: errorMessage(err) })
    } finally {
      setBusy(false)
    }
  }

  return (
    <section className="page">
      <h1>Profil Saya</h1>
      <dl className="facts">
        <dt>Nama</dt>
        <dd>{user.full_name}</dd>
        <dt>Username</dt>
        <dd>{user.username}</dd>
        <dt>Peran</dt>
        <dd>{ROLE_LABELS[user.role] || user.role}</dd>
      </dl>

      <form className="card form" onSubmit={submit}>
        <h2>Ganti password</h2>
        <label>
          Password saat ini
          <PasswordInput value={form.current_password} onChange={set('current_password')} autoComplete="current-password" required />
        </label>
        <label>
          Password baru (minimal 8 karakter)
          <PasswordInput value={form.new_password} onChange={set('new_password')} autoComplete="new-password" minLength={8} required />
        </label>
        <label>
          Ulangi password baru
          <PasswordInput value={form.confirm} onChange={set('confirm')} autoComplete="new-password" required />
        </label>
        {error.message && (
          <p className="error" role="alert">
            {error.message}
          </p>
        )}
        {done && <p className="ok" role="status">Password berhasil diganti.</p>}
        <button type="submit" disabled={busy}>
          Simpan
        </button>
      </form>
    </section>
  )
}
