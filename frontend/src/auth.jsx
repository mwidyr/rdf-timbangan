import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { api } from './api.js'

export const AuthContext = createContext(null)
export const useAuth = () => useContext(AuthContext)

const TOKEN_KEY = 'token'
const readToken = () => {
  try {
    return localStorage.getItem(TOKEN_KEY)
  } catch {
    return null
  }
}
const writeToken = (t) => {
  try {
    if (t) localStorage.setItem(TOKEN_KEY, t)
    else localStorage.removeItem(TOKEN_KEY)
  } catch {
    /* storage unavailable: the session just will not survive a reload */
  }
}

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null)
  const [loading, setLoading] = useState(Boolean(readToken()))

  const logout = useCallback(() => {
    writeToken(null)
    setUser(null)
  }, [])

  // A 401 from any call means the session is gone (expired, or the account was disabled): go back to login.
  useEffect(() => {
    const id = api.interceptors.response.use(
      (r) => r,
      (err) => {
        const isLoginCall = err.config?.url?.includes('/auth/login')
        if (err.response?.status === 401 && !isLoginCall) logout()
        return Promise.reject(err)
      },
    )
    return () => api.interceptors.response.eject(id)
  }, [logout])

  useEffect(() => {
    if (!readToken()) return
    api
      .get('/auth/me')
      .then((r) => setUser(r.data))
      .catch(() => writeToken(null))
      .finally(() => setLoading(false))
  }, [])

  const login = useCallback(async (username, password) => {
    const r = await api.post('/auth/login', { username, password })
    writeToken(r.data.token)
    setUser(r.data.user)
  }, [])

  const value = useMemo(() => ({ user, loading, login, logout }), [user, loading, login, logout])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
