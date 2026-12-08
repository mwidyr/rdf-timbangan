import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import Logos from './Logos.jsx'

describe('Logos', () => {
  it('shows DLH, UPST and K3 in the order the client asked for, each with alt text', () => {
    render(<Logos />)
    const alts = screen.getAllByRole('img').map((i) => i.getAttribute('alt'))
    expect(alts).toEqual([
      'Logo Dinas Lingkungan Hidup Provinsi DKI Jakarta',
      'Logo Unit Pengelola Sampah Terpadu',
      'Logo K3',
    ])
  })
})
