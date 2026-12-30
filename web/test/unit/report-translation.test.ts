import { describe, expect, it } from 'vitest'
import { translationPatch } from '../../app/utils/report-translation'

const machine = { id: 'm', text: 'Faktur', origin: 'machine', reviewRequired: true }
const reviewed = { id: 'r', text: 'Kirim', origin: 'machine', reviewRequired: false }

describe('saving translations', () => {
  it('sends nothing when nothing was changed or read', () => {
    expect(translationPatch([machine, reviewed], { edits: {}, readTexts: {} })).toBeUndefined()
  })

  it('approves a machine translation as the user read it', () => {
    const input = { edits: {}, readTexts: { m: 'Faktur' } }

    expect(translationPatch([machine], input)).toEqual({ edits: [], reviewedIds: ['m'] })
  })

  it('does not approve a text that changed after it was read', () => {
    const rewritten = { ...machine, text: 'Tagihan' }

    expect(translationPatch([rewritten], { edits: {}, readTexts: { m: 'Faktur' } })).toBeUndefined()
  })

  it('sends a correction with its review, and without one leaves it to be reviewed', () => {
    const edits = { r: 'Dikirim' }

    expect(translationPatch([reviewed], { edits, readTexts: { r: 'Kirim' } })).toEqual({
      edits: [{ id: 'r', text: 'Dikirim' }],
      reviewedIds: [],
    })
    expect(translationPatch([reviewed], { edits, readTexts: { r: 'Dikirim' } })).toEqual({
      edits: [{ id: 'r', text: 'Dikirim' }],
      reviewedIds: ['r'],
    })
  })
})
