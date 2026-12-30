import type { Schemas } from '~/api/api-client'
import { areaLabel } from './decision'
import type { ResponsibilityAssignment } from './decision'

export type AcceptanceSummary = Schemas['AcceptanceSummary']
export type AcceptanceCommitment = Schemas['AcceptanceCommitment']
export type PriorAcceptance = Schemas['PriorAcceptance']

export const completionErrorMessages = {
  ACCEPTANCE_REVIEW_CHANGED:
    'The Agreed Scope changed in the meantime. Review it again before completing.',
  ACCEPTANCE_REVIEW_COMPLETED: 'This review is already completed.',
  ACCEPTANCE_REVIEW_NOT_CONFIRMED: 'Confirm the Agreed Scope before completing the review.',
}

/**
 * The decisions of completed reviews that a person with this assignment may
 * supersede: the same responsibility, for at least the same area.
 */
export function supersedableDecisions(
  prior: PriorAcceptance[],
  {
    responsibility,
    businessAreaId,
  }: Pick<ResponsibilityAssignment, 'responsibility' | 'businessAreaId'>,
): { value: string; label: string }[] {
  return prior.flatMap(({ reviewName, decisions }) =>
    decisions
      .filter(
        (decision) =>
          decision.responsibility === responsibility &&
          (!businessAreaId || decision.businessAreaId === businessAreaId),
      )
      .map((decision) => ({
        value: decision.id,
        label: `${reviewName}: ${decision.decisionMaker}, ${areaLabel(decision)}, ${decision.decidedOn}`,
      })),
  )
}
