import { describe, expect, it } from 'vitest'
import {
  breakageText,
  dayStartInstant,
  dayEndInstant,
  measureMovementText,
  movementSections,
  problemText,
  scopeGrowthText,
} from '../../app/utils/trend'

const requirement = {
  reference: 'PAY-003',
  title: 'Retry a payment',
  criterionText: 'A retried payment charges once',
  mandatory: true,
}

describe('dates of a period', () => {
  const now = new Date('2026-03-10T09:00:00Z')

  it('covers the whole of both days in UTC', () => {
    expect(dayStartInstant('2026-03-01')).toBe('2026-03-01T00:00:00Z')
    expect(dayEndInstant('2026-03-05', now)).toBe('2026-03-05T23:59:59.999999Z')
  })

  it('leaves a day that has not ended to the server, which means now', () => {
    expect(dayEndInstant('2026-03-10', now)).toBeUndefined()
  })

  it('ignores what is not a date', () => {
    expect(dayStartInstant('yesterday')).toBeUndefined()
    expect(dayEndInstant(undefined, now)).toBeUndefined()
  })
})

describe('plain-language movement', () => {
  it('says that a share fell even though the count did not', () => {
    expect(
      measureMovementText(
        'Requirements Met',
        { count: 1, percent: 100 },
        1,
        { count: 1, percent: 50 },
        2,
      ),
    ).toBe('Requirements Met fell from 1 of 1 (100%) to 1 of 2 (50%).')
  })

  it('says that a measure held', () => {
    const measure = { count: 1, percent: 50 }
    expect(measureMovementText('Delivery Progress', measure, 2, measure, 2)).toBe(
      'Delivery Progress stayed at 1 of 2 (50%).',
    )
  })

  it('tells a lost function from a new expectation that is not met', () => {
    expect(breakageText({ ...requirement, kind: 'regression' })).toBe(
      'PAY-003 Retry a payment stopped working: “A retried payment charges once”.',
    )
    expect(breakageText({ ...requirement, kind: 'new_expectation' })).toBe(
      'PAY-003 Retry a payment does not meet a new expectation: “A retried payment charges once”.',
    )
  })

  it('says how often an outstanding problem has come back', () => {
    expect(
      problemText({ ...requirement, status: 'recurring_issue', regressions: 3, mandatory: false }),
    ).toBe(
      'PAY-003 Retry a payment has stopped working again (3 times so far): “A retried payment charges once” (optional criterion).',
    )
  })

  it('names growth of the Agreed Scope', () => {
    expect(scopeGrowthText(1, 2)).toBe('The Agreed Scope grew from 1 to 2 requirements.')
    expect(scopeGrowthText(2, 2)).toBe('The Agreed Scope stayed at 2 requirements.')
  })
})

describe('movement of a period', () => {
  const event = {
    ...requirement,
    at: '2026-03-02T10:00:00Z',
    requirementId: 'r1',
    priority: 'essential',
    criterionId: 'c1',
    kind: '',
    reason: '',
    businessImpact: '',
  }
  const ref = { requirementId: 'r2', reference: 'PAY-004', title: 'Refund', priority: 'important' }

  it('explains scope growth, withdrawn evidence and lost function apart', () => {
    const sections = movementSections({
      scopeChanges: [
        {
          at: '2026-03-01T10:00:00Z',
          agreementRevision: 2,
          added: [ref],
          removed: [],
          revised: [],
        },
      ],
      withdrawnEvidence: [{ ...event, reason: 'The provider changed' }],
      regressions: [{ ...event, kind: 'regression', businessImpact: 'Customers pay twice' }],
      newFailures: [],
      recoveries: [],
      problems: [],
    })

    expect(
      sections.map(({ title, items }) => [title, items.map(({ text, detail }) => [text, detail])]),
    ).toEqual([
      ['Changes to the Agreed Scope', [['Revision 2 added PAY-004 Refund.', undefined]]],
      [
        'What broke',
        [
          [
            'PAY-003 Retry a payment stopped working: “A retried payment charges once”.',
            'What it costs the business: Customers pay twice',
          ],
        ],
      ],
      ['What was restored', []],
      [
        'Evidence QA withdrew',
        [
          [
            'PAY-003 Retry a payment needs checking again: “A retried payment charges once”.',
            'Why: The provider changed. This is not a confirmed failure.',
          ],
        ],
      ],
      ['Still not working at the end of the period', []],
    ])
  })
})
