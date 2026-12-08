import { useState } from 'react'
import { Navigate } from 'react-router-dom'
import { errorMessage } from '../api.js'
import Icon from '../components/Icon.jsx'
import Logos from '../components/Logos.jsx'
import PasswordInput from '../components/PasswordInput.jsx'
import { useAuth } from '../auth.jsx'

export default function Login() {
  const { user, login } = useAuth()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  if (user) return <Navigate to="/" replace />

  const submit = async (e) => {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      await login(username, password)
    } catch (err) {
      setError(errorMessage(err, 'Login gagal.'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="login-wrap">
      <form className="card login" onSubmit={submit}>
        <Logos className="logos-login" />
        <div className="login-brand">
          <Icon name="leaf" size={44} />
          <div>
            <strong>RDF PLANT</strong>
            <span>BANTARGEBANG</span>
          </div>
        </div>
        <h1>Masuk</h1>
        <p className="muted">Sistem Timbangan</p>
        <label>
          Username
          <input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" autoFocus required />
        </label>
        <label>
          Password
          <PasswordInput value={password} onChange={(e) => setPassword(e.target.value)} autoComplete="current-password" required />
        </label>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        <button type="submit" disabled={busy}>
          {busy ? 'Masuk...' : 'Masuk'}
        </button>
      </form>
    </div>
  )
}
