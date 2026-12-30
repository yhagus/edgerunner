import { describe, expect, it } from 'vitest'
import { supersedableDecisions } from '~/utils/acceptance-completion'
import type { PriorAcceptance } from '~/utils/acceptance-completion'

const prior = [
  {
    reviewName: 'Spring release',
    decisions: [
      {
        id: 'finance',
        responsibility: 'decision_maker',
        businessAreaId: 'area-finance',
        businessAreaName: 'Finance',
        decisionMaker: 'Fiona',
        decidedOn: '2026-01-05',
      },
      {
        id: 'advice',
        responsibility: 'advisory_reviewer',
        businessAreaId: 'area-finance',
        businessAreaName: 'Finance',
        decisionMaker: 'Ali',
        decidedOn: '2026-01-05',
      },
      {
        id: 'whole',
        responsibility: 'decision_maker',
        businessAreaId: '',
        businessAreaName: '',
        decisionMaker: 'Oscar',
        decidedOn: '2026-01-06',
      },
    ],
  },
] as unknown as PriorAcceptance[]

const idsFor = (responsibility: string, businessAreaId: string) =>
  supersedableDecisions(prior, { responsibility, businessAreaId }).map(({ value }) => value)

describe('supersedableDecisions', () => {
  it('lets a whole-review Decision Maker supersede any decision of that responsibility', () => {
    expect(idsFor('decision_maker', '')).toEqual(['finance', 'whole'])
  })

  it('lets an area Decision Maker supersede only decisions of that area', () => {
    expect(idsFor('decision_maker', 'area-finance')).toEqual(['finance'])
    expect(idsFor('decision_maker', 'area-operations')).toEqual([])
  })

  it('names the review, the Decision Maker and the date of each', () => {
    expect(
      supersedableDecisions(prior, { responsibility: 'advisory_reviewer', businessAreaId: '' }),
    ).toEqual([{ value: 'advice', label: 'Spring release: Ali, Finance, 2026-01-05' }])
  })
})
