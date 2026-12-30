import { describe, expect, it } from 'vitest'
import { exclusionLabel, ruleChoices, runnableCriterionIds } from '~/utils/change-impact'

describe('automatic checks', () => {
  it('offers the criteria of the most important requirements first', () => {
    const scope = [
      {
        reference: 'B',
        priority: 'desirable',
        criteria: [{ id: 'b', text: 'Later' }],
      },
      {
        reference: 'A',
        priority: 'essential',
        criteria: [{ id: 'a', text: 'First' }],
      },
    ]

    expect(ruleChoices(scope).map(({ criterionId }) => criterionId)).toEqual(['a', 'b'])
  })

  it('runs only the wordings that a rule still covers', () => {
    const criteria = [
      { criterionId: 'kept', outdated: false },
      { criterionId: 'reworded', outdated: true },
    ]

    expect(runnableCriterionIds({ criteria })).toEqual(['kept'])
  })

  it('shows a reason it does not know as the server sent it', () => {
    expect(exclusionLabel('REVOKED')).toBe('Its rule was revoked')
    expect(exclusionLabel('SOMETHING_NEW')).toBe('SOMETHING_NEW')
  })
})
