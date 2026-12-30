import { describe, expect, it } from 'vitest'
import {
  causeText,
  changeText,
  isEssentialAtRisk,
  measureText,
  nextActionLines,
} from '~/utils/progress'

describe('measureText', () => {
  it('shows the count, the agreed total and the percentage', () => {
    expect(measureText({ count: 80, percent: 66.7 }, 120)).toBe('80 of 120 (66.7%)')
  })

  it('says that nothing is agreed instead of 0%', () => {
    expect(measureText({ count: 0, percent: null }, 0)).toBe('None agreed')
  })
})

describe('causeText', () => {
  it.each([
    ['agreement_confirmed', '', '', 'Agreed Scope confirmed'],
    ['scope_change_approved', '', '', 'Scope Change approved'],
    ['delivery_update', 'FIN-7', 'partially_delivered', 'FIN-7 delivery: Partially delivered'],
    ['result_confirmed', 'FIN-7', 'failed', 'FIN-7 result confirmed: Failed'],
    [
      'reverification_required',
      'FIN-7',
      'The server was replaced',
      'FIN-7 Reverification required: The server was replaced',
    ],
  ])('words %s', (kind, reference, detail, text) => {
    expect(causeText({ kind, requirementId: '', reference, detail })).toBe(text)
  })
})

describe('changeText', () => {
  const change = { requirementId: 'r1', reference: 'FIN-7' }

  it('separates a change of scope from a change of a measure', () => {
    expect(changeText({ ...change, measure: 'scope', added: true })).toBe(
      'FIN-7 entered the Agreed Scope',
    )
    expect(changeText({ ...change, measure: 'met', added: false })).toBe(
      'FIN-7 left Requirements Met',
    )
  })
})

describe('isEssentialAtRisk', () => {
  const reason = {
    requirementId: 'r1',
    reference: 'FIN-7',
    title: 'Issue invoices',
  }

  it.each(['changes_required', 'reverification_required'])(
    'warns about an Essential requirement with %s',
    (code) => {
      expect(isEssentialAtRisk([{ ...reason, code, priority: 'essential', nextAction: '' }])).toBe(
        true,
      )
    },
  )

  it('does not warn about other priorities or work that is not checked yet', () => {
    const reasons = [
      {
        ...reason,
        code: 'changes_required',
        priority: 'important',
        nextAction: '',
      },
      {
        ...reason,
        code: 'awaiting_verification',
        priority: 'essential',
        nextAction: '',
      },
    ]

    expect(isEssentialAtRisk(reasons)).toBe(false)
  })
})

describe('nextActionLines', () => {
  it('takes one action per line and leaves out blank lines', () => {
    expect(nextActionLines(' Fix FIN-7 \n\n Check again\n')).toEqual(['Fix FIN-7', 'Check again'])
  })
})
