import { describe, expect, it } from 'vitest'
import { maskFromDrag, hasPlayedThrough } from '../../app/utils/screenshot-mask'
import {
  editionLabel,
  maskedMedia,
  reportMediaRows,
  toggledMedia,
} from '../../app/utils/report-media'

const picture = { left: 10, top: 10, width: 100, height: 50, naturalWidth: 200, naturalHeight: 100 }

describe('maskFromDrag', () => {
  it('covers the dragged area in the pixels of the picture', () => {
    expect(maskFromDrag({ x: 60, y: 35 }, { x: 20, y: 20 }, picture)).toEqual({
      x: 20,
      y: 20,
      width: 80,
      height: 30,
    })
  })

  it('stays within the picture', () => {
    expect(maskFromDrag({ x: 0, y: 0 }, { x: 500, y: 500 }, picture)).toEqual({
      x: 0,
      y: 0,
      width: 200,
      height: 100,
    })
  })

  it('ignores a click without a drag', () => {
    expect(maskFromDrag({ x: 20, y: 20 }, { x: 20, y: 20 }, picture)).toBeUndefined()
  })
})

const ranges = (...spans: [number, number][]) => ({
  length: spans.length,
  start: (index: number) => spans[index]?.[0] ?? 0,
  end: (index: number) => spans[index]?.[1] ?? 0,
})

describe('hasPlayedThrough', () => {
  it('accepts a recording watched from start to end', () => {
    expect(hasPlayedThrough(ranges([0, 9.9]), 10)).toBe(true)
  })

  it('rejects a recording that was skipped through', () => {
    expect(hasPlayedThrough(ranges([0, 2], [8, 10]), 10)).toBe(false)
  })
})

const candidate = {
  id: 'shot',
  evidenceId: 'attempt',
  kind: 'screenshot',
  name: 'refund.png',
  available: true,
}
const selected = {
  id: 'shot',
  evidenceId: 'attempt',
  kind: 'screenshot',
  masks: [{ x: 1, y: 1, width: 2, height: 2 }],
  reviewedBy: null,
  reviewedAt: '',
}

describe('reportMediaRows', () => {
  it('pairs what the evidence can show with what is selected', () => {
    expect(reportMediaRows([candidate], [selected])).toEqual([{ ...candidate, selected }])
  })

  it('keeps selected media that is gone, to be omitted', () => {
    expect(reportMediaRows([], [selected])).toEqual([
      {
        id: 'shot',
        evidenceId: 'attempt',
        kind: 'screenshot',
        name: 'Removed file',
        available: false,
        selected,
      },
    ])
  })
})

describe('toggledMedia', () => {
  it('adds media without redactions', () => {
    expect(toggledMedia([], candidate)).toEqual([{ id: 'shot', evidenceId: 'attempt', masks: [] }])
  })

  it('omits media that is already selected', () => {
    expect(toggledMedia([selected], candidate)).toEqual([])
  })

  it('replaces the redactions of one item and keeps the others', () => {
    const other = { ...selected, id: 'other' }
    expect(maskedMedia([selected, other], 'shot', [])).toEqual([
      { id: 'shot', evidenceId: 'attempt', masks: [] },
      { id: 'other', evidenceId: 'attempt', masks: other.masks },
    ])
  })
})

describe('editionLabel', () => {
  it('names an Acceptance Report revision by its permanent reference', () => {
    expect(editionLabel({ type: 'acceptance', reference: 'AR-0001', number: 2 })).toBe(
      'AR-0001, revision 2',
    )
  })

  it('names a Progress Report revision by its number', () => {
    expect(editionLabel({ type: 'progress', reference: '', number: 1 })).toBe(
      'Progress Report, revision 1',
    )
  })
})
