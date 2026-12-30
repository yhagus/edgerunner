import * as v from 'valibot'
import { wordingSchema } from './acceptance-review-schema'
import { namesOf, scopeChangeLimits } from './scope-change'

const requiredText = (max: number, message: string) =>
  v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty(message),
    v.maxLength(max, `Use at most ${max} characters`),
  )
const date = v.pipe(v.string(), v.nonEmpty('Choose a date'))

export const proposalSchema = v.object({
  reason: requiredText(scopeChangeLimits.reason, 'Say why the scope should change'),
  representative: requiredText(scopeChangeLimits.person, 'Name who decides'),
  responsiblePeople: v.pipe(
    v.string(),
    v.check((lines) => namesOf(lines).length > 0, 'Name at least one person'),
    v.check(
      (lines) => namesOf(lines).length <= scopeChangeLimits.responsiblePeople,
      `Name at most ${scopeChangeLimits.responsiblePeople} people`,
    ),
  ),
  raisedOn: date,
  requirements: v.array(
    v.variant('action', [
      v.object({ action: v.picklist(['keep', 'remove']) }),
      v.object({ action: v.literal('revise'), wording: wordingSchema }),
    ]),
  ),
})

export const decisionSchema = v.object({
  outcome: v.picklist(['approved', 'rejected'], 'Choose what was decided'),
  evidence: requiredText(scopeChangeLimits.evidence, 'Record what shows the decision'),
  decidedOn: date,
})
