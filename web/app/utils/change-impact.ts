import type { Schemas } from '~/api/api-client'
import { businessPriorities } from '~/utils/business-requirement'

export type ChangeImpact = Schemas['ChangeImpact']
export type CheckRule = Schemas['CheckRule']
export type AutomaticCheckResult = Schemas['AutomaticCheckResult']

/** What the guided action asks of the agent. The review itself is read by its tools. */
export const assessChangesRequest =
  'Assess recent changes for the Acceptance Review selected for this chat. Read the agreed expectations, their evidence and the commits recorded with it with get_change_baselines, compare those commits with the latest code using git_diff, and record with record_change_impact which criteria may be affected and why, Essential ones first. The recorded commits do not prove what was deployed. Put risks beyond the agreement under outOfScope.'

const exclusionLabels: Record<string, string> = {
  NOT_AUTHORIZED: 'No rule of yours authorizes it',
  REVOKED: 'Its rule was revoked',
  REWORDED: 'Its rule authorizes an earlier wording',
  FORBIDDEN: 'You may no longer start Test Runs for it',
  NOT_COVERED: 'No confirmed coverage names a Test Spec that exists',
  UNAVAILABLE: 'The run cannot be set up as the rule says',
}

export function exclusionLabel(reason: string): string {
  return exclusionLabels[reason] ?? reason
}

export const checkRuleErrorMessages = {
  ACCEPTANCE_REVIEW_COMPLETED: 'This review is completed. Use a Follow-up Review.',
  VERIFICATION_OUTDATED: 'The Agreed Scope changed. Close this and try again.',
}

interface ScopedRequirement {
  reference: string
  priority: string
  criteria: { id: string; text: string }[]
}

export interface RuleChoice {
  criterionId: string
  text: string
  reference: string
  priority: string
}

function priorityRank(priority: string): number {
  const rank = Object.keys(businessPriorities).indexOf(priority)
  return rank < 0 ? Number.MAX_SAFE_INTEGER : rank
}

/** The agreed criteria that a check rule can authorize, Essential ones first. */
export function ruleChoices(requirements: ScopedRequirement[]): RuleChoice[] {
  return requirements
    .toSorted((a, b) => priorityRank(a.priority) - priorityRank(b.priority))
    .flatMap(({ reference, priority, criteria }) =>
      criteria.map(({ id, text }) => ({
        criterionId: id,
        text,
        reference,
        priority,
      })),
    )
}

/** A reworded or removed criterion is not covered by its rule any more. */
export function runnableCriterionIds(rule: {
  criteria: { criterionId: string; outdated: boolean }[]
}): string[] {
  return rule.criteria.filter(({ outdated }) => !outdated).map(({ criterionId }) => criterionId)
}
