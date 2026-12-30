import type { Schemas } from '~/api/api-client'

export type CheckPlan = Schemas['CheckPlan']
export type PlannedCheck = Schemas['PlannedCheck']

/** The API's limit of criteria that one focus authorizes. */
export const maxCheckCriteria = 200

const proposeResults =
  'Read the agreed scope with get_acceptance_context and check only the criteria it marks with check. Run the Test Specs that cover them where there are any, and propose what you found with record_verification_results, citing the Test Runs. A passed Test Run alone does not show that a criterion is met.'

/** The guided checks, by the mode of the check plan. */
export const checkModes = {
  outstanding: {
    label: 'Verify outstanding requirements',
    icon: 'i-lucide-clipboard-check',
    empty: 'Every criterion here has a confirmed result for this delivery.',
    request: `Verify the outstanding requirements of the Acceptance Review selected for this chat. ${proposeResults}`,
  },
  issues: {
    label: 'Recheck outstanding issues',
    icon: 'i-lucide-rotate-cw',
    empty: 'No failure here is waiting for a recheck.',
    request: `Recheck the outstanding issues of the Acceptance Review selected for this chat. ${proposeResults}`,
  },
} as const

export type CheckMode = keyof typeof checkModes

interface AreaRequirement {
  businessAreaId: string
  criteria: { id: string }[]
}

/**
 * What a new selection keeps of the criteria that `focus` authorizes the agent
 * to check: saving a focus replaces them, and another review or area may not
 * have them.
 */
export function keptCheckIds(
  focus: { reviewId: string; checkCriterionIds: string[] } | undefined,
  selection: { reviewId: string; businessAreaId: string },
  requirements: AreaRequirement[],
): string[] {
  if (focus?.reviewId !== selection.reviewId) return []
  const selectable = new Set(
    requirements
      .filter(
        ({ businessAreaId }) =>
          !selection.businessAreaId || businessAreaId === selection.businessAreaId,
      )
      .flatMap(({ criteria }) => criteria.map(({ id }) => id)),
  )
  return focus.checkCriterionIds.filter((id) => selectable.has(id))
}
