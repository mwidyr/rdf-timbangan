import axios from 'axios'

// Base URL is "/api" in production (nginx proxies it to the backend) and the full backend URL in dev.
export const api = axios.create({ baseURL: import.meta.env.VITE_API_URL || '/api' })

api.interceptors.request.use((config) => {
  let token = null
  try {
    token = localStorage.getItem('token')
  } catch {
    /* storage unavailable */
  }
  if (token) config.headers.Authorization = `Bearer ${token}`
  return config
})

// Turns an API error into a message for the user, preferring the server's own (Indonesian) text.
const capitalize = (s) => (typeof s === 'string' && s ? s[0].toUpperCase() + s.slice(1) : s)
export const errorMessage = (err, fallback = 'Terjadi kesalahan. Coba lagi.') =>
  capitalize(err?.response?.data?.error) || (err?.request ? 'Server tidak terjangkau.' : fallback)

// The field a validation error is about (so a form can mark it), or undefined.
export const errorField = (err) => err?.response?.data?.field
