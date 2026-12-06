import { useState } from 'react'
import Icon from './Icon.jsx'

// Password field with a show/hide toggle. Other props go to the <input>, so callers keep their own
// label, autoComplete, and handlers.
export default function PasswordInput(props) {
  const [shown, setShown] = useState(false)
  return (
    <span className="pw-field">
      <input {...props} type={shown ? 'text' : 'password'} />
      <button type="button" className="pw-toggle" onClick={() => setShown((s) => !s)} aria-label={shown ? 'Sembunyikan password' : 'Tampilkan password'} aria-pressed={shown}>
        <Icon name={shown ? 'eyeOff' : 'eye'} size={18} />
      </button>
    </span>
  )
}
