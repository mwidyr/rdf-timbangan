import PasswordInput from '../components/PasswordInput.jsx'
import { useCallback, useEffect, useState } from 'react'
import { api, errorMessage } from '../api.js'
import { useAuth } from '../auth.jsx'
import { ROLE_LABELS, ROLE_OPTIONS } from '../text.js'

const EMPTY = { username: '', full_name: '', role: 'weighing_admin', password: '' }

export default function Users() {
  const { user: me } = useAuth()
  const [users, setUsers] = useState([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [form, setForm] = useState(EMPTY)
  const [formError, setFormError] = useState('')
  const [resetFor, setResetFor] = useState(null)
  const [newPassword, setNewPassword] = useState('')
  const [notice, setNotice] = useState('')

  const load = useCallback(async () => {
    try {
      const r = await api.get('/users/')
      setUsers(r.data)
      setError('')
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const create = async (e) => {
    e.preventDefault()
    setFormError('')
    try {
      await api.post('/users/', form)
      setForm(EMPTY)
      load()
    } catch (err) {
      setFormError(errorMessage(err))
    }
  }

  const patch = async (u, changes) => {
    setError('')
    try {
      await api.patch(`/users/${u.id}`, changes)
      load()
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  const reset = async (e) => {
    e.preventDefault()
    setError('')
    try {
      await api.post(`/users/${resetFor.id}/reset-password`, { new_password: newPassword })
      setNotice(`Password ${resetFor.username} berhasil diatur ulang. Sampaikan password baru ke pemiliknya.`)
      setResetFor(null)
      setNewPassword('')
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  return (
    <section className="page">
      <h1>Pengguna</h1>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {notice && (
        <p className="ok" role="status">
          {notice}
        </p>
      )}

      {loading ? (
        <p className="muted">Memuat...</p>
      ) : users.length === 0 ? (
        <p className="muted">Belum ada pengguna.</p>
      ) : (
        <table className="table">
          <thead>
            <tr>
              <th>Nama</th>
              <th>Username</th>
              <th>Peran</th>
              <th>Status</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {users.map((u) => {
              const self = u.id === me.id
              return (
                <tr key={u.id} className={u.is_active ? '' : 'inactive'}>
                  <td>{u.full_name}</td>
                  <td>{u.username}</td>
                  <td>
                    <select className="role-select" value={u.role} disabled={self} onChange={(e) => patch(u, { role: e.target.value })} aria-label={`Peran ${u.username}`}>
                      {ROLE_OPTIONS.map((o) => (
                        <option key={o.value} value={o.value}>
                          {o.label}
                        </option>
                      ))}
                    </select>
                  </td>
                  <td>{u.is_active ? 'Aktif' : 'Nonaktif'}</td>
                  <td className="actions">
                    <button type="button" className="btn-secondary" disabled={self} onClick={() => patch(u, { is_active: !u.is_active })}>
                      {u.is_active ? 'Nonaktifkan' : 'Aktifkan'}
                    </button>
                    <button type="button" className="btn-secondary" onClick={() => {
                        setNotice('')
                        setResetFor(u)
                      }}>
                      Reset password
                    </button>
                  </td>
                </tr>
              )
            })}
          </tbody>
        </table>
      )}

      {resetFor && (
        <form className="card form" onSubmit={reset}>
          <h2>Reset password: {resetFor.username}</h2>
          <label>
            Password baru (minimal 8 karakter)
            <PasswordInput value={newPassword} onChange={(e) => setNewPassword(e.target.value)} minLength={8} required autoFocus />
          </label>
          <div className="row">
            <button type="submit">Simpan</button>
            <button type="button" className="btn-secondary" onClick={() => setResetFor(null)}>
              Batal
            </button>
          </div>
        </form>
      )}

      <form className="card form" onSubmit={create}>
        <h2>Tambah pengguna</h2>
        <label>
          Username
          <input value={form.username} onChange={(e) => setForm({ ...form, username: e.target.value })} required />
        </label>
        <label>
          Nama lengkap
          <input value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} required />
        </label>
        <label>
          Peran
          <select value={form.role} onChange={(e) => setForm({ ...form, role: e.target.value })}>
            {ROLE_OPTIONS.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          Password awal (minimal 8 karakter)
          <PasswordInput value={form.password} onChange={(e) => setForm({ ...form, password: e.target.value })} minLength={8} required />
        </label>
        {formError && (
          <p className="error" role="alert">
            {formError}
          </p>
        )}
        <button type="submit">Tambah</button>
      </form>
    </section>
  )
}
