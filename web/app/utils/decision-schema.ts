import * as v from 'valibot'

/** The API's limits, see api/project/v1/decision.proto and internal/biz/decision.go. */
export const decisionLimits = {
  person: 200,
  evidence: 10_000,
  commitment: 2_000,
  reason: 2_000,
  conditions: 50,
} as const

const requiredText = (max: number, message: string) =>
  v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty(message),
    v.maxLength(max, `Use at most ${max} characters`),
  )

export const assignmentSchema = v.object({
  participant: requiredText(decisionLimits.person, 'Name the person'),
  responsibility: v.picklist(
    [
      'decision_maker',
      'advisory_reviewer',
      'business_reviewer',
      'delivery_representative',
      'business_representative',
    ],
    'Choose the responsibility',
  ),
})

const conditionSchema = v.object({
  commitment: requiredText(decisionLimits.commitment, 'Say what was committed'),
  owner: requiredText(decisionLimits.person, 'Name the owner'),
  dueOn: v.pipe(v.string(), v.nonEmpty('Choose a due date')),
})

/** USelect takes no empty value. */
export const noSupersession = 'none'

const decisionFields = {
  supersedesDecisionId: v.optional(v.string(), noSupersession),
  reason: v.optional(
    v.pipe(
      v.string(),
      v.trim(),
      v.maxLength(decisionLimits.reason, `Use at most ${decisionLimits.reason} characters`),
    ),
    '',
  ),
  decidedOn: v.pipe(v.string(), v.nonEmpty('Choose a date')),
  evidence: requiredText(decisionLimits.evidence, 'Say what shows this decision'),
}

/** Only an acceptance with conditions keeps the conditions of the form. */
const outcomeSchema = v.variant(
  'outcome',
  [
    v.object({
      outcome: v.literal('accepted_with_conditions'),
      ...decisionFields,
      conditions: v.pipe(
        v.array(conditionSchema),
        v.minLength(1, 'Add at least one condition'),
        v.maxLength(decisionLimits.conditions, `Add at most ${decisionLimits.conditions}`),
      ),
    }),
    v.object({
      outcome: v.picklist(['accepted', 'changes_required', 'decision_deferred']),
      ...decisionFields,
    }),
  ],
  'Choose the decision',
)

export const acceptanceDecisionSchema = v.pipe(
  outcomeSchema,
  v.forward(
    v.partialCheck(
      [['supersedesDecisionId'], ['reason']],
      ({ supersedesDecisionId, reason }) =>
        supersedesDecisionId === noSupersession || reason !== '',
      'Say why it is superseded',
    ),
    ['reason'],
  ),
)

export type AcceptanceDecisionOutput = v.InferOutput<typeof acceptanceDecisionSchema>

/** What the API takes about superseding. A reason goes only with a decision. */
export function supersessionBody({
  supersedesDecisionId,
  reason,
}: Pick<AcceptanceDecisionOutput, 'supersedesDecisionId' | 'reason'>) {
  return supersedesDecisionId === noSupersession
    ? { supersedesDecisionId: '', reason: '' }
    : { supersedesDecisionId, reason }
}
