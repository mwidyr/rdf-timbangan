import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import NotesPanel from './NotesPanel.jsx'
import QualityTrend from './QualityTrend.jsx'

const api = vi.hoisted(() => ({ get: vi.fn(), post: vi.fn(), put: vi.fn() }))
vi.mock('../api.js', () => ({ api, errorMessage: (e, f) => e?.response?.data?.error || f }))

const days = ['2026-11-06', '2026-11-07', '2026-11-08', '2026-11-09', '2026-11-10', '2026-11-11', '2026-11-12']
const points = days.map((date, i) => ({ date, score: i === 5 ? null : 6 + i * 0.5 }))

beforeEach(() => {
  api.get.mockReset()
  api.post.mockReset()
  api.put.mockReset()
})

describe('NotesPanel', () => {
  const notes = { items: [{ id: 1, note_date: '2026-11-10', plant: null, body: 'Perbaikan mesin sortir selesai', author: 'Budi' }] }

  it('lists notes for a read-only role without a form', async () => {
    api.get.mockResolvedValue({ data: notes })
    render(<NotesPanel canWrite={false} />)
    expect(await screen.findByText(/Perbaikan mesin sortir selesai/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Simpan Catatan' })).not.toBeInTheDocument()
  })

  it('saves a note and reloads the list', async () => {
    api.get.mockResolvedValue({ data: notes })
    api.post.mockResolvedValue({ data: {} })
    render(<NotesPanel canWrite />)
    await screen.findByText(/Perbaikan mesin/)
    const save = screen.getByRole('button', { name: 'Simpan Catatan' })
    expect(save).toBeDisabled()
    fireEvent.change(screen.getByLabelText('Catatan harian'), { target: { value: 'LFW masih proses data' } })
    fireEvent.click(save)
    await waitFor(() => expect(api.post).toHaveBeenCalledWith('/daily-notes/', expect.objectContaining({ body: 'LFW masih proses data' })))
    await waitFor(() => expect(api.get).toHaveBeenCalledTimes(2))
  })

  it('shows the server message when saving fails', async () => {
    api.get.mockResolvedValue({ data: { items: [] } })
    api.post.mockRejectedValue({ response: { data: { error: 'catatan maksimal 255 karakter' } } })
    render(<NotesPanel canWrite />)
    fireEvent.change(await screen.findByLabelText('Catatan harian'), { target: { value: 'x' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan Catatan' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('catatan maksimal 255 karakter')
  })
})

describe('QualityTrend', () => {
  it('draws the last 7 days with a gap for the missing day and no form for read-only roles', async () => {
    api.get.mockResolvedValue({ data: { plant: 'gabungan', points } })
    render(<QualityTrend canWrite={false} />)
    const chart = await screen.findByRole('img', { name: /Quality trend/ })
    expect(chart.querySelectorAll('circle')).toHaveLength(6)
    expect(chart.querySelectorAll('path')).toHaveLength(2)
    expect(chart.querySelectorAll('text[font-weight="600"]')).toHaveLength(6) // one value label per scored day
    expect(screen.queryByRole('form', { name: 'Input quality trend' })).not.toBeInTheDocument()
  })

  it('reloads for the chosen plant', async () => {
    api.get.mockResolvedValue({ data: { plant: 'gabungan', points } })
    render(<QualityTrend canWrite={false} />)
    await screen.findByRole('img', { name: /Quality trend/ })
    fireEvent.change(screen.getByLabelText('Plant quality trend'), { target: { value: 'lfw' } })
    await waitFor(() => expect(api.get).toHaveBeenLastCalledWith('/quality-trends/', { params: { plant: 'lfw' } }))
  })

  it('keeps the 7-day default and asks for 30 days when chosen', async () => {
    api.get.mockResolvedValue({ data: { plant: 'gabungan', points } })
    render(<QualityTrend canWrite={false} />)
    await screen.findByRole('img', { name: /Quality trend/ })
    expect(api.get).toHaveBeenLastCalledWith('/quality-trends/', { params: { plant: 'gabungan' } })
    fireEvent.change(screen.getByLabelText('Rentang quality trend'), { target: { value: '30' } })
    await waitFor(() => expect(api.get).toHaveBeenLastCalledWith('/quality-trends/', { params: { plant: 'gabungan', days: 30 } }))
  })

  it('submits a score for a plant and date', async () => {
    api.get.mockResolvedValue({ data: { plant: 'gabungan', points } })
    api.put.mockResolvedValue({ data: {} })
    render(<QualityTrend canWrite />)
    const form = await screen.findByRole('form', { name: 'Input quality trend' })
    fireEvent.change(form.querySelector('input[type=number]'), { target: { value: '8.5' } })
    fireEvent.click(screen.getByRole('button', { name: 'Simpan skor' }))
    await waitFor(() => expect(api.put).toHaveBeenCalledWith('/quality-trends/', expect.objectContaining({ plant: 'msw', score: 8.5 })))
  })
})
