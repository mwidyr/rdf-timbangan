import { act, render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import TVScreen from './TVScreen.jsx'

const get = vi.hoisted(() => vi.fn())
vi.mock('../api.js', () => ({ api: { get } }))

const summary = {
  name: 'Hanggar Sampah Lama (LFW)', plant: 'lfw', date: '2026-11-12', updated_at: '2026-11-12T09:30:00+07:00', refresh_seconds: 600,
  incoming: { net_kg: 30000, trips: 1 }, processing: { net_kg: 17880, trips: 2 }, output: { net_kg: 5000, trips: 1 },
}

const show = () =>
  render(
    <MemoryRouter initialEntries={['/tv/lama#token=abc']}>
      <Routes>
        <Route path="/tv/:slug" element={<TVScreen />} />
      </Routes>
    </MemoryRouter>,
  )

// Braces matter: a beforeEach that returns the mock makes vitest call it again as a teardown.
beforeEach(() => {
  get.mockReset()
})

const failWith = (err) => get.mockImplementation(() => Promise.reject(err))

describe('TVScreen', () => {
  it('reads the token from the link fragment, sends it as a header, and shows the three production figures', async () => {
    get.mockResolvedValue({ data: summary })
    show()
    expect(await screen.findByText('30,0')).toBeInTheDocument()
    expect(screen.getByText('17,9')).toBeInTheDocument()
    expect(screen.getByText('5,0')).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 1, name: 'Hanggar Sampah Lama' })).toBeInTheDocument()
    expect(get).toHaveBeenCalledWith('/tv/lama', { headers: { 'X-Screen-Token': 'abc' } })
    expect(screen.queryByText('TIDAK TERHUBUNG')).not.toBeInTheDocument()
  })

  it('fits the 384 x 192 stage', async () => {
    get.mockResolvedValue({ data: summary })
    const { container } = show()
    await screen.findByText('30,0')
    const stage = container.querySelector('.tv-stage')
    expect(stage.style.width).toBe('384px')
    expect(stage.style.height).toBe('192px')
  })

  it('refreshes on its own and keeps the last figures with a warning when the server is unreachable', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    get.mockResolvedValueOnce({ data: { ...summary, refresh_seconds: 5 } })
    show()
    await screen.findByText('30,0')
    failWith(Object.assign(new Error('network'), { request: {} }))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5100)
    })
    await waitFor(() => expect(screen.getByText('TIDAK TERHUBUNG')).toBeInTheDocument())
    expect(screen.getByText('30,0')).toBeInTheDocument()
  })

  it('says the link is invalid on 403 instead of showing numbers', async () => {
    failWith(Object.assign(new Error('forbidden'), { response: { status: 403 } }))
    show()
    expect(await screen.findByRole('alert')).toHaveTextContent('Tautan layar tidak valid')
    expect(screen.queryByText('TIDAK TERHUBUNG')).not.toBeInTheDocument()
  })
})
