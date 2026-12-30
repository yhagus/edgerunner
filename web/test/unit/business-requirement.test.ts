import { describe, expect, it } from 'vitest'
import {
  inputOfRequirement,
  newRequirementBody,
  requirementChanges,
} from '~/utils/business-requirement'
import type { BusinessRequirement } from '~/utils/business-requirement'

const saved: BusinessRequirement = {
  source: '',
  basis: '',
  id: 'r1',
  projectId: 'p1',
  businessAreaId: 'a1',
  businessAreaName: 'Billing',
  reference: 'FIN-7',
  title: 'Issue invoices',
  description: 'Within a day of dispatch.',
  priority: 'essential',
  criteria: [
    { id: 'c1', text: 'An invoice is emailed', mandatory: true, wordingRevision: 0 },
    { id: 'c2', text: 'It can be downloaded', mandatory: false, wordingRevision: 0 },
  ],
  createdAt: '2026-12-30T10:00:00Z',
  updatedAt: '2026-12-30T10:00:00Z',
}

describe('a new Business Requirement', () => {
  it('sends a reference without surrounding spaces, and new criteria without an ID', () => {
    const body = newRequirementBody({
      businessAreaId: 'a1',
      reference: ' FIN-7 ',
      title: ' Issue invoices ',
      description: '',
      priority: 'important',
      criteria: [{ id: '', text: ' An invoice is emailed ', mandatory: true, wordingRevision: 0 }],
    })

    expect(body).toEqual({
      businessAreaId: 'a1',
      reference: 'FIN-7',
      title: 'Issue invoices',
      description: '',
      priority: 'important',
      criteria: [{ id: '', text: 'An invoice is emailed', mandatory: true, wordingRevision: 0 }],
    })
  })
})

describe('changes to a Business Requirement', () => {
  it('names only what changed, never the Requirement Reference', () => {
    const before = inputOfRequirement(saved)

    const changes = requirementChanges(before, { ...before, title: 'Send invoices' })

    expect(changes).toEqual({ title: 'Send invoices' })
  })

  it('replaces all criteria, keeping the ID of those that stay', () => {
    const before = inputOfRequirement(saved)

    const changes = requirementChanges(before, {
      ...before,
      criteria: [
        { id: 'c2', text: 'It can be downloaded', mandatory: true, wordingRevision: 0 },
        { id: '', text: 'It names the order', mandatory: true, wordingRevision: 0 },
      ],
    })

    expect(changes).toEqual({
      criteria: [
        { id: 'c2', text: 'It can be downloaded', mandatory: true, wordingRevision: 0 },
        { id: '', text: 'It names the order', mandatory: true, wordingRevision: 0 },
      ],
    })
  })
})
