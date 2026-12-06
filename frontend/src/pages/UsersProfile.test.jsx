import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const store = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), patch: vi.fn() }))
vi.mock('../api.js', () => ({
  api: store,
  errorMessage: (err) => err?.response?.data?.error || 'error',
  errorField: () => undefined,
}))
vi.mock('../auth.jsx', () => ({ useAuth: () => ({ user: { id: 1, username: 'pengawas', full_name: 'Pengawas Demo', role: 'plant_manager' } }) }))

import Profile from './Profile.jsx'
import Users from './Users.jsx'

beforeEach(() => {
  vi.clearAllMocks()
  store.get.mockResolvedValue({ data: [{ id: 2, username: 'anggota', full_name: 'Anggota Demo', role: 'weighing_admin', is_active: true }] })
  store.post.mockResolvedValue({ data: {} })
})

describe('Users page', () => {
  it('confirms a password reset', async () => {
    render(<Users />)
    fireEvent.click(await screen.findByRole('button', { name: 'Reset password' }))
    fireEvent.change(screen.getByLabelText(/Password baru/), { target: { value: 'passwordbaru1' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Password anggota berhasil diatur ulang')
    expect(store.post).toHaveBeenCalledWith('/users/2/reset-password', { new_password: 'passwordbaru1' })
  })
})

describe('Profile page', () => {
  it('clears the earlier error as soon as the user types again', async () => {
    store.post.mockRejectedValueOnce({ response: { data: { error: 'password saat ini salah' } } })
    render(<Profile />)
    const [current, next, again] = [...document.querySelectorAll('input[type=password]')]
    fireEvent.change(current, { target: { value: 'salahsalah' } })
    fireEvent.change(next, { target: { value: 'passwordbaru1' } })
    fireEvent.change(again, { target: { value: 'passwordbaru1' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('password saat ini salah')
    fireEvent.change(current, { target: { value: 'benar12345' } })
    await waitFor(() => expect(screen.queryByRole('alert')).not.toBeInTheDocument())
  })

  it('lets the new password equal the current one', async () => {
    render(<Profile />)
    const [current, next, again] = [...document.querySelectorAll('input[type=password]')]
    for (const el of [current, next, again]) fireEvent.change(el, { target: { value: 'samasama123' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan' }))
    expect(await screen.findByRole('status')).toHaveTextContent('Password berhasil diganti')
  })
})
