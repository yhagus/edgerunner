import { describe, expect, it } from 'vitest'
import { regressionCounts, requirementRegression } from '~/utils/regression'
import type { FailureHistory } from '~/utils/regression'

function history(over: Partial<FailureHistory> = {}): FailureHistory {
  return {
    requirementId: 'r1',
    reference: 'PAY-003',
    title: 'Retry a payment',
    priority: 'essential',
    criterionId: 'c1',
    criterionText: 'A retry charges once',
    mandatory: true,
    status: 'previously_working',
    failures: [],
    ...over,
  }
}

function failed(businessImpact: string): FailureHistory['failures'][number] {
  const attempt = {
    id: 'a1',
    reviewId: 'v1',
    requirementId: 'r1',
    criterionId: 'c1',
    criterionText: 'A retry charges once',
    wordingRevision: 1,
    agreementRevision: 1,
    deliveryStatus: 'delivered',
    result: 'failed',
    observer: 'Dana',
    observedOn: '2026-01-05',
    observation: 'Charged twice',
    files: [],
    correctsAttemptId: '',
    sourceAttemptId: '',
    recordedBy: { id: 'u1', name: 'Sam Lee' },
    recordedAt: '2026-01-05T10:00:00Z',
    confirmation: null,
    businessImpact,
    origin: 'manual',
    state: 'confirmed',
    rejection: null,
    references: [],
  }
  return {
    kind: 'regression',
    priorSuccess: null,
    failed: [{ attempt, reviewName: 'Release 1.1' }],
    recovery: null,
  }
}

describe('requirementRegression', () => {
  it('shows a recurring criterion ahead of a restored one, with what it costs', () => {
    const failures = [
      history({ criterionId: 'c2', status: 'restored' }),
      history({ status: 'recurring_issue', failures: [failed('Customers are charged twice')] }),
    ]

    expect(requirementRegression(failures, 'r1')).toEqual({
      status: 'recurring_issue',
      businessImpacts: ['Customers are charged twice'],
    })
  })

  it('ignores optional criteria, other requirements and failures that are no Regression', () => {
    const failures = [
      history({ mandatory: false }),
      history({ requirementId: 'r2' }),
      history({ status: '' }),
    ]

    expect(requirementRegression(failures, 'r1')).toBeUndefined()
  })
})

describe('regressionCounts', () => {
  it('names each requirement of a measure once by its reference and title', () => {
    const summary = {
      outstandingRequirementIds: ['r1'],
      restoredRequirementIds: [],
      recurringRequirementIds: ['r1'],
      affectedEssentialRequirementIds: ['r1'],
    }

    const counts = regressionCounts(summary, [history(), history({ criterionId: 'c2' })])

    expect(counts.map(({ label, requirements }) => [label, requirements])).toEqual([
      ['Outstanding', ['PAY-003 Retry a payment']],
      ['Restored', []],
      ['Recurring', ['PAY-003 Retry a payment']],
      ['Affected Essential', ['PAY-003 Retry a payment']],
    ])
  })
})
