import { beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('./api.js', () => ({ api }))
import { downloadExport } from './download.js'

beforeEach(() => {
  vi.clearAllMocks()
  URL.createObjectURL = vi.fn(() => 'blob:x')
  URL.revokeObjectURL = vi.fn()
})

describe('downloadExport', () => {
  it('fetches the file as a blob and saves it under the server-given name', async () => {
    api.get.mockResolvedValue({ data: new Blob(['x']), headers: { 'content-disposition': 'attachment; filename="penerimaan-2026-11-10.xlsx"' } })
    const clicked = []
    const orig = HTMLAnchorElement.prototype.click
    HTMLAnchorElement.prototype.click = function () { clicked.push(this.download) }
    await downloadExport('/receipts/export', { shift: '1' }, 'fallback.xlsx')
    HTMLAnchorElement.prototype.click = orig
    expect(api.get).toHaveBeenCalledWith('/receipts/export', { params: { shift: '1' }, responseType: 'blob' })
    expect(clicked).toEqual(['penerimaan-2026-11-10.xlsx'])
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:x')
  })

  it('uses the fallback name when the server sends none', async () => {
    api.get.mockResolvedValue({ data: new Blob(['x']), headers: {} })
    const clicked = []
    const orig = HTMLAnchorElement.prototype.click
    HTMLAnchorElement.prototype.click = function () { clicked.push(this.download) }
    await downloadExport('/x', {}, 'fallback.xlsx')
    HTMLAnchorElement.prototype.click = orig
    expect(clicked).toEqual(['fallback.xlsx'])
  })

  it('turns a blob error body back into the server message', async () => {
    api.get.mockRejectedValue({ response: { data: new Blob([JSON.stringify({ error: 'peran Anda tidak dapat mengekspor' })]) } })
    await expect(downloadExport('/x', {}, 'f.xlsx')).rejects.toMatchObject({ response: { data: { error: 'peran Anda tidak dapat mengekspor' } } })
  })
})
