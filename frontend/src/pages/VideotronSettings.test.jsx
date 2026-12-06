import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import VideotronSettings from './VideotronSettings.jsx'

const store = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn() }))
vi.mock('../api.js', () => ({ api: store, errorMessage: (e, f) => e?.response?.data?.error || f }))

const items = [
  { slug: 'baru', name: 'Hanggar Sampah Baru (MSW)', plant: 'msw', token: 'tok-baru', rotated_at: '2026-11-12T09:00:00+07:00' },
  { slug: 'lama', name: 'Hanggar Sampah Lama (LFW)', plant: 'lfw', token: 'tok-lama', rotated_at: '2026-11-12T09:00:00+07:00' },
]

beforeEach(() => {
  store.get.mockReset().mockResolvedValue({ data: { items } })
  store.post.mockReset().mockResolvedValue({ data: {} })
})

describe('VideotronSettings', () => {
  it('lists each screen with its link and a test view', async () => {
    render(<VideotronSettings />)
    const row = (await screen.findByText('Hanggar Sampah Baru (MSW)')).closest('tr')
    expect(within(row).getByText('/tv/baru#token=tok-baru')).toBeInTheDocument()
    expect(within(row).getByRole('link', { name: 'Buka tes tampilan' })).toHaveAttribute('href', `${window.location.origin}/tv/baru#token=tok-baru`)
  })

  it('rotates a token only after a second confirmation', async () => {
    render(<VideotronSettings />)
    const row = (await screen.findByText('Hanggar Sampah Lama (LFW)')).closest('tr')
    fireEvent.click(within(row).getByRole('button', { name: 'Ganti token' }))
    expect(store.post).not.toHaveBeenCalled()
    fireEvent.click(within(row).getByRole('button', { name: 'Ya, ganti token' }))
    await waitFor(() => expect(store.post).toHaveBeenCalledWith('/tv-screens/lama/rotate'))
    expect(await screen.findByRole('status')).toHaveTextContent('Token diganti')
  })
})
