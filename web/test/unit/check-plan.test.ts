import { describe, expect, it } from 'vitest'
import { keptCheckIds } from '~/utils/check-plan'

const focus = { reviewId: 'v1', checkCriterionIds: ['billing', 'support'] }
const requirements = [
  { businessAreaId: 'a1', criteria: [{ id: 'billing' }] },
  { businessAreaId: 'a2', criteria: [{ id: 'support' }] },
]

describe('keptCheckIds', () => {
  it('keeps the authorization when the same review and areas stay selected', () => {
    const selection = { reviewId: 'v1', businessAreaId: '' }

    expect(keptCheckIds(focus, selection, requirements)).toEqual(['billing', 'support'])
  })

  it('drops the criteria outside a narrowed Business Area', () => {
    const selection = { reviewId: 'v1', businessAreaId: 'a2' }

    expect(keptCheckIds(focus, selection, requirements)).toEqual(['support'])
  })

  it('carries no authorization over to another review', () => {
    const selection = { reviewId: 'v2', businessAreaId: '' }

    expect(keptCheckIds(focus, selection, requirements)).toEqual([])
  })
})
