import { describe, expect, it } from 'vitest'
import {
  deliveryText,
  draftChanges,
  excludeRequirement,
  inputOfReview,
  selectionFrom,
} from '~/utils/acceptance-review'
import type { AcceptanceReview } from '~/utils/acceptance-review'

const invoices = {
  requirementId: 'r1',
  businessAreaId: 'a1',
  businessAreaName: 'Billing',
  reference: 'FIN-7',
  title: 'Issue invoices',
  source: '',
  basis: '',
  description: '',
  priority: 'essential',
  criteria: [{ id: 'c1', text: 'An invoice is emailed', mandatory: true, wordingRevision: 0 }],
}
const draft: AcceptanceReview = {
  id: 'v1',
  projectId: 'p1',
  name: 'Spring release',
  releaseVersion: '2.0',
  phase: '',
  deliverySequence: '',
  deliveryOrder: 1,
  status: 'draft',
  draftVersion: 4,
  agreementRevision: 0,
  scope: { requirements: [invoices], exclusions: [] },
  originalAgreement: null,
  followUpOfReviewId: '',
  completedAt: null,
  completedBy: { id: '', name: '' },
  createdAt: '2026-12-30T10:00:00Z',
  updatedAt: '2026-12-30T10:00:00Z',
}

describe('changes to a draft Acceptance Review', () => {
  it('names the version it starts from and only what changed', () => {
    const before = inputOfReview(draft)

    const changes = draftChanges(before, { ...before, deliveryOrder: 2 }, draft.draftVersion)

    expect(changes).toEqual({ draftVersion: 4, deliveryOrder: 2 })
  })

  it('replaces the requirements, keeping the ID of each criterion that stays', () => {
    const before = inputOfReview(draft)
    const after = inputOfReview(draft)
    after.requirements[0]?.criteria.push({
      id: '',
      text: ' It names the order ',
      mandatory: false,
      wordingRevision: 0,
    })

    const changes = draftChanges(before, after, 4)

    expect(changes.requirements).toEqual([
      {
        requirementId: 'r1',
        title: 'Issue invoices',
        description: '',
        priority: 'essential',
        criteria: [
          { id: 'c1', text: 'An invoice is emailed', mandatory: true, wordingRevision: 0 },
          { id: '', text: 'It names the order', mandatory: false, wordingRevision: 0 },
        ],
      },
    ])
  })

  it('moves an excluded requirement out of the scope, with a reason still to give', () => {
    const excluded = excludeRequirement(inputOfReview(draft), 'r1')

    expect(excluded.requirements).toEqual([])
    expect(excluded.exclusions).toEqual([
      { requirementId: 'r1', reference: 'FIN-7', description: '' },
    ])
  })
})

describe('selecting requirements from a previous review', () => {
  it('copies the whole scope, exclusions included, when everything is chosen', () => {
    expect(selectionFrom('v0', ['r1', 'r2'], ['r2', 'r1'])).toEqual({ sourceReviewId: 'v0' })
  })

  it('names the requirements when only some are chosen', () => {
    expect(selectionFrom('v0', ['r1'], ['r1', 'r2'])).toEqual({
      sourceReviewId: 'v0',
      requirementIds: ['r1'],
    })
  })
})

describe('the delivery of a review', () => {
  it('names the parallel line, or the main one', () => {
    expect(deliveryText({ deliverySequence: '', deliveryOrder: 2 })).toBe('Main, 2')
    expect(deliveryText({ deliverySequence: 'Mobile', deliveryOrder: 1 })).toBe('Mobile, 1')
  })
})
