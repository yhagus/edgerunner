import { describe, expect, it } from 'vitest'
import { reportWords } from '../../app/utils/report-language'

const half = { count: 2, percent: 66.7 }
const id = reportWords('id')

describe('the words of an Indonesian report', () => {
  it('uses the agreed terms and a decimal comma', () => {
    expect(id.measures.met).toBe('Kebutuhan yang Terpenuhi')
    expect(id.badges.outcomes.reverification_required.label).toBe('Perlu verifikasi ulang')
    expect(id.measureText(half, 3)).toBe('2 dari 3 (66,7%)')
    expect(id.measureText({ count: 0, percent: null }, 0)).toBe('Belum ada yang disepakati')
  })

  it('keeps the figures and references of a movement', () => {
    expect(id.measureMovement('Kemajuan Penyerahan', { count: 1, percent: 33.3 }, 3, half, 3)).toBe(
      'Kemajuan Penyerahan naik dari 1 dari 3 (33,3%) menjadi 2 dari 3 (66,7%).',
    )
    expect(
      id.movement.breakage({
        kind: 'regression',
        reference: 'FIN-1',
        title: 'Faktur',
        criterionText: 'Faktur terkirim',
        mandatory: false,
      }),
    ).toBe('FIN-1 Faktur berhenti berfungsi: “Faktur terkirim” (kriteria opsional).')
  })
})

describe('the words of an English report', () => {
  it('reads as the dashboard does', () => {
    const en = reportWords('en')

    expect(en.measureText(half, 3)).toBe('2 of 3 (66.7%)')
    expect(en.omitted(['criteria'])).toBe(
      'Filtered for this audience: acceptance criteria are left out. The figures count everything.',
    )
  })
})
