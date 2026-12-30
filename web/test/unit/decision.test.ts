import { safeParse } from 'valibot'
import { describe, expect, it } from 'vitest'
import { decisionState } from '~/utils/decision'
import type { Decisions } from '~/utils/decision'
import { acceptanceDecisionSchema } from '~/utils/decision-schema'
import { groupPermissions } from '~/utils/permission'

const decision = (id: string, agreementRevision: number, supersedesId = '') => ({
  id,
  assignmentId: 'finance',
  agreementRevision,
  supersedesId,
})

function record(
  currentDecisionId: string,
  decisions: ReturnType<typeof decision>[],
  { revokedAt = null as string | null, inScope = true } = {},
) {
  return {
    agreementRevision: 2,
    assignments: [{ id: 'finance', currentDecisionId, revokedAt, inScope }],
    decisions,
  } as unknown as Decisions
}

describe('decisionState', () => {
  const first = decision('first', 2)

  it.each([
    ['counts the latest decision on the current agreement', record('first', [first]), 'current'],
    [
      'sets aside one that a later decision replaced',
      record('second', [first, decision('second', 2, 'first')]),
      'superseded',
    ],
    [
      'sets aside one given on an earlier agreement',
      record('', [decision('first', 1)]),
      'earlier_agreement',
    ],
    [
      'sets aside one of a revoked responsibility',
      record('first', [first], { revokedAt: '2026-12-30T00:00:00Z' }),
      'revoked',
    ],
    [
      'sets aside one for an area that left the scope',
      record('first', [first], { inScope: false }),
      'out_of_scope',
    ],
  ])('%s', (_, decisions, state) => {
    const [oldest] = decisions.decisions
    expect(oldest && decisionState(oldest, decisions)).toBe(state)
  })
})

describe('acceptanceDecisionSchema', () => {
  const input = {
    outcome: 'accepted_with_conditions',
    decidedOn: '2026-12-01',
    evidence: 'Signed minutes',
    conditions: [{ commitment: 'Fix rounding', owner: 'Dana', dueOn: '2027-01-15' }],
  }

  it('asks for at least one condition of an acceptance with conditions', () => {
    expect(safeParse(acceptanceDecisionSchema, { ...input, conditions: [] }).success).toBe(false)
  })

  it('asks for the due date of each condition', () => {
    const conditions = [{ commitment: 'Fix rounding', owner: 'Dana', dueOn: '' }]
    expect(safeParse(acceptanceDecisionSchema, { ...input, conditions }).success).toBe(false)
  })

  it('leaves conditions out of any other outcome', () => {
    const parsed = safeParse(acceptanceDecisionSchema, { ...input, outcome: 'accepted' })
    expect(parsed.output).not.toHaveProperty('conditions')
  })
})

describe('groupPermissions', () => {
  it('says what the assign action assigns', () => {
    expect(groupPermissions(['user_acceptance:read', 'user_acceptance:assign'])).toEqual([
      {
        resource: 'User acceptance',
        actions: ['read', 'assign responsibilities'],
      },
    ])
  })
})
