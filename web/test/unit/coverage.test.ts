import { describe, expect, test } from 'vitest'
import {
  areasOfScope,
  confirmableProposalIds,
  withGuidedRequest,
  type AcceptanceCoverage,
} from '../../app/utils/coverage'

const entry = (id: string) => ({
  id,
  coverage: 'covered',
  assets: [],
  note: '',
  proposedByName: 'Sam',
  proposedAt: '2026-01-01T00:00:00Z',
  confirmedByName: null,
  confirmedAt: '',
})

const criterion = (criterionId: string, proposalId?: string) => ({
  criterionId,
  text: criterionId,
  mandatory: true,
  state: 'unassessed',
  confirmed: null,
  proposal: proposalId ? entry(proposalId) : null,
})

describe('confirmableProposalIds', () => {
  test('lists every unconfirmed proposal of every requirement', () => {
    const requirements = [
      { criteria: [criterion('a', 'p1'), criterion('b')] },
      { criteria: [criterion('c', 'p2')] },
    ] as AcceptanceCoverage['requirements']

    expect(confirmableProposalIds(requirements)).toEqual(['p1', 'p2'])
  })
})

describe('areasOfScope', () => {
  test('names each Business Area of the agreed requirements once, by name', () => {
    const requirements = [
      { businessAreaId: '2', businessAreaName: 'Orders' },
      { businessAreaId: '1', businessAreaName: 'Billing' },
      { businessAreaId: '2', businessAreaName: 'Orders' },
    ]

    expect(areasOfScope(requirements)).toEqual([
      { id: '1', name: 'Billing' },
      { id: '2', name: 'Orders' },
    ])
  })
})

describe('withGuidedRequest', () => {
  test('keeps what was already typed above the request', () => {
    expect(withGuidedRequest('Mind refunds. ', 'Assess coverage.')).toBe(
      'Mind refunds.\n\nAssess coverage.',
    )
  })

  test('is the request alone for an empty prompt', () => {
    expect(withGuidedRequest('  ', 'Assess coverage.')).toBe('Assess coverage.')
  })

  test('does not add the same request twice', () => {
    expect(withGuidedRequest('Assess coverage.', 'Assess coverage.')).toBe('Assess coverage.')
  })
})
