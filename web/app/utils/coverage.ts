import type { Schemas } from '~/api/api-client'

export type AcceptanceCoverage = Schemas['AcceptanceCoverage']
export type AcceptanceFocus = Schemas['AcceptanceFocus']
export type AcceptanceRisk = Schemas['AcceptanceRisk']
export type CoveredRequirement = Schemas['CoveredRequirement']
export type CoveredCriterion = Schemas['CoveredCriterion']
export type CoverageEntry = Schemas['CoverageEntry']

/** The API's limit, see api/project/v1/acceptance_assistance.proto. */
export const testingFocusLength = 1000

export const coverageStates = {
  unassessed: { label: 'Not assessed', color: 'neutral' },
  covered: { label: 'Covered', color: 'success' },
  partial: { label: 'Partly covered', color: 'warning' },
  missing: { label: 'No check', color: 'error' },
  manual: { label: 'Needs manual work', color: 'info' },
} as const

export function coverageStateOf(state: string) {
  return state in coverageStates
    ? coverageStates[state as keyof typeof coverageStates]
    : coverageStates.unassessed
}

export const coverageErrorMessages = {
  COVERAGE_OUTDATED:
    'The Agreed Scope changed since this was proposed. Dismiss it, then assess coverage again.',
  ACCEPTANCE_REVIEW_NOT_CONFIRMED: 'Only a review with a confirmed Agreed Scope can be selected.',
}

/** What the guided action asks of the agent. The selection itself is read by its tools. */
export const assessCoverageRequest = `Assess coverage of the Acceptance Review selected for this chat. Read the agreed scope with get_acceptance_context, read the Scenarios and Test Specs, and record with record_coverage_assessment which of them cover each criterion, where there are gaps and what needs manual work. A @uat tag or a passed Test Run alone covers nothing. Put risks beyond the agreement under outOfScope.`

/** Adds a guided request to what the user already typed, so that nothing is lost. */
export function withGuidedRequest(prompt: string, request: string): string {
  const typed = prompt.trim()
  if (typed.includes(request)) return typed
  return typed ? `${typed}\n\n${request}` : request
}

export function confirmableProposalIds(requirements: CoveredRequirement[]): string[] {
  return requirements.flatMap(({ criteria }) =>
    criteria.flatMap(({ proposal }) => (proposal ? [proposal.id] : [])),
  )
}

export function areasOfScope(
  requirements: Pick<CoveredRequirement, 'businessAreaId' | 'businessAreaName'>[],
) {
  const names = new Map(
    requirements.map(({ businessAreaId, businessAreaName }) => [businessAreaId, businessAreaName]),
  )
  return [...names]
    .map(([id, name]) => ({ id, name }))
    .toSorted((a, b) => a.name.localeCompare(b.name))
}
