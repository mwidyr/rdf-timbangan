import { act, render, screen, waitFor, within } from '@testing-library/react'
import { MemoryRouter, Route, Routes } from 'react-router-dom'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import TVScreen, { visibleRegions } from './TVScreen.jsx'

const get = vi.hoisted(() => vi.fn())
vi.mock('../api.js', () => ({ api: { get } }))

const summary = {
  name: 'Hanggar Sampah Lama (LFW)', plant: 'lfw', date: '2026-11-12', updated_at: '2026-11-12T09:30:00+07:00', refresh_seconds: 600,
  fresh_waste: { net_kg: 30000, trips: 4, regions: [{ region: 'JAKARTA BARAT', net_kg: 17880, trips: 3 }, { region: 'UPST', net_kg: 12120, trips: 1 }] },
  tps3r: { net_kg: 5000, trips: 1, regions: [{ region: 'JAKARTA TIMUR', net_kg: 5000, trips: 1 }] },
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
  it('reads the token from the link fragment, sends it as a header, and shows Fresh Waste and TPS 3R per region', async () => {
    get.mockResolvedValue({ data: summary })
    show()
    const fresh = await screen.findByTestId('tv-fresh')
    expect(within(fresh).getByText('30,0')).toBeInTheDocument()
    expect(within(fresh).getByText('4 ritase')).toBeInTheDocument()
    expect(within(fresh).getByText('Barat')).toBeInTheDocument()
    expect(within(fresh).getByText('17,9')).toBeInTheDocument()
    expect(within(fresh).getByText('Upst')).toBeInTheDocument()
    const tps = screen.getByTestId('tv-tps')
    expect(within(tps).getAllByText('5,0')).toHaveLength(2)
    expect(within(tps).getByText('Timur')).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 1, name: 'Hanggar Sampah Lama' })).toBeInTheDocument()
    expect(get).toHaveBeenCalledWith('/tv/lama', { headers: { 'X-Screen-Token': 'abc' } })
    expect(screen.queryByText('TIDAK TERHUBUNG')).not.toBeInTheDocument()
  })

  it('keeps five regions and sums the rest into Lainnya when there are more than six', () => {
    const many = Array.from({ length: 8 }, (_, i) => ({ region: `R${i + 1}`, net_kg: 1000, trips: 1 }))
    const shown = visibleRegions(many)
    expect(shown).toHaveLength(6)
    expect(shown[5]).toEqual({ region: 'Lainnya', net_kg: 3000, trips: 3 })
    expect(visibleRegions(many.slice(0, 6))).toHaveLength(6)
  })

  it('fits the 384 x 192 stage', async () => {
    get.mockResolvedValue({ data: summary })
    const { container } = show()
    await screen.findByTestId('tv-fresh')
    const stage = container.querySelector('.tv-stage')
    expect(stage.style.width).toBe('384px')
    expect(stage.style.height).toBe('192px')
  })

  it('refreshes on its own and keeps the last figures with a warning when the server is unreachable', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    get.mockResolvedValueOnce({ data: { ...summary, refresh_seconds: 5 } })
    show()
    await screen.findByTestId('tv-fresh')
    failWith(Object.assign(new Error('network'), { request: {} }))
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5100)
    })
    await waitFor(() => expect(screen.getByText('TIDAK TERHUBUNG')).toBeInTheDocument())
    expect(within(screen.getByTestId('tv-fresh')).getByText('30,0')).toBeInTheDocument()
  })

  it('says the link is invalid on 403 instead of showing numbers', async () => {
    failWith(Object.assign(new Error('forbidden'), { response: { status: 403 } }))
    show()
    expect(await screen.findByRole('alert')).toHaveTextContent('Tautan layar tidak valid')
    expect(screen.queryByText('TIDAK TERHUBUNG')).not.toBeInTheDocument()
  })
})
