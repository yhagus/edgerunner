import { describe, expect, it } from 'vitest'
import type { AcceptanceReview, ScopeRequirement } from '~/utils/acceptance-review'
import {
  changeStatus,
  inputOfProposal,
  proposalBody,
  proposalErrorName,
} from '~/utils/scope-change'
import type { ProposalInput, ScopeChange } from '~/utils/scope-change'

const invoices: ScopeRequirement = {
  source: '',
  basis: '',
  requirementId: 'r1',
  businessAreaId: 'a1',
  businessAreaName: 'Billing',
  reference: 'FIN-7',
  title: 'Issue invoices',
  description: '',
  priority: 'essential',
  criteria: [{ id: 'c1', text: 'An invoice is emailed', mandatory: true, wordingRevision: 1 }],
}
const refunds: ScopeRequirement = { ...invoices, requirementId: 'r2', reference: 'FIN-8' }
const review: AcceptanceReview = {
  id: 'v1',
  projectId: 'p1',
  name: 'Spring release',
  releaseVersion: '',
  phase: '',
  deliverySequence: '',
  deliveryOrder: 1,
  status: 'confirmed',
  draftVersion: 2,
  agreementRevision: 3,
  scope: { requirements: [invoices, refunds], exclusions: [] },
  originalAgreement: null,
  followUpOfReviewId: '',
  completedAt: null,
  completedBy: { id: '', name: '' },
  createdAt: '2026-12-30T10:00:00Z',
  updatedAt: '2026-12-30T10:00:00Z',
}
const rejected: ScopeChange = {
  id: 's1',
  reviewId: 'v1',
  agreementRevision: 2,
  status: 'pending',
  outdated: true,
  reason: 'Refunds are late',
  representative: 'Dana',
  responsiblePeople: ['Sam', 'Kim'],
  raisedOn: '2026-12-01',
  supersedesId: '',
  proposedBy: { id: 'u1', name: 'Quinn' },
  createdAt: '2026-12-01T10:00:00Z',
  decision: null,
  changes: [
    { kind: 'removal', before: refunds, after: null },
    {
      kind: 'revision',
      before: invoices,
      after: {
        ...invoices,
        title: 'Send invoices',
        criteria: [
          ...invoices.criteria,
          { id: 'gone', text: 'New', mandatory: false, wordingRevision: 0 },
        ],
      },
    },
  ],
}

function choice(input: ProposalInput, place: number) {
  const found = input.requirements[place]
  if (!found) throw new Error(`No requirement ${place}`)
  return found
}

describe('proposalBody', () => {
  it('names only the removed and reworded requirements, against the current revision', () => {
    const input = inputOfProposal(review, '2026-12-30')
    choice(input, 0).action = 'revise'
    choice(input, 1).action = 'remove'
    choice(input, 0).wording.title = ' Send invoices '
    input.responsiblePeople = 'Sam\n\n Kim '

    expect(proposalBody(input, review)).toMatchObject({
      agreementRevision: 3,
      responsiblePeople: ['Sam', 'Kim'],
      raisedOn: '2026-12-30',
      removals: ['r2'],
      revisions: [{ requirementId: 'r1', title: 'Send invoices', priority: 'essential' }],
    })
  })

  it('leaves out a revision that changes no wording', () => {
    const input = inputOfProposal(review, '2026-12-30')
    choice(input, 0).action = 'revise'

    expect(proposalBody(input, review).revisions).toEqual([])
  })
})

describe('inputOfProposal', () => {
  it('starts from a superseded change, dropping criterion IDs the scope lacks', () => {
    const input = inputOfProposal(review, '2026-12-30', rejected)

    expect(input.reason).toBe('Refunds are late')
    expect(input.responsiblePeople).toBe('Sam\nKim')
    expect(input.requirements.map(({ action }) => action)).toEqual(['revise', 'remove'])
    expect(choice(input, 0).wording.criteria.map(({ id }) => id)).toEqual(['c1', ''])
  })
})

describe('proposalErrorName', () => {
  it('places an error of a revision at the requirement it was made on', () => {
    const input = inputOfProposal(review, '2026-12-30')
    choice(input, 1).action = 'revise'
    choice(input, 1).wording.title = 'Refund'

    expect(proposalErrorName('revisions.0.title', input, review)).toBe(
      'requirements.1.wording.title',
    )
    expect(proposalErrorName('responsiblePeople.1', input, review)).toBe('responsiblePeople')
  })
})

describe('changeStatus', () => {
  it('calls a pending change against an older agreement outdated', () => {
    expect(changeStatus(rejected).label).toBe('Outdated')
    expect(changeStatus({ ...rejected, outdated: false }).label).toBe('Pending approval')
  })
})
