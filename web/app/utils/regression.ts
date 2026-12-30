import type { Schemas } from '~/api/api-client'

export type FailureHistory = Schemas['FailureHistory']
export type FailureEpisode = Schemas['FailureEpisode']
export type RegressionSummary = Schemas['RegressionSummary']

export const regressionStatuses = {
  previously_working: { label: 'Previously working', color: 'error' },
  recurring_issue: { label: 'Recurring issue', color: 'error' },
  restored: { label: 'Restored', color: 'success' },
} as const

export const failureKinds = {
  regression: { label: 'Regression', color: 'error' },
  new_expectation: { label: 'New expectation', color: 'info' },
  previously_undetected: { label: 'Previously undetected problem', color: 'warning' },
} as const

/** What stakeholders see of a requirement that has regressed. */
export interface RequirementRegression {
  status: keyof typeof regressionStatuses
  /** Of the outstanding failures, each as QA last worded it. */
  businessImpacts: string[]
}

/** The most pressing first. */
const statusOrder = ['recurring_issue', 'previously_working', 'restored'] as const

/** Only mandatory criteria count, as in the measures of the API. */
export function requirementRegression(
  failures: FailureHistory[],
  requirementId: string,
): RequirementRegression | undefined {
  const own = failures.filter(
    (history) => history.requirementId === requirementId && history.mandatory,
  )
  const status = statusOrder.find((candidate) =>
    own.some((history) => history.status === candidate),
  )
  if (!status) return undefined
  const businessImpacts = own.map(outstandingImpact).filter((impact) => impact !== '')
  return { status, businessImpacts }
}

/** What an unrecovered failure costs the business; empty for none. */
export function outstandingImpact({ failures }: FailureHistory): string {
  const last = failures.at(-1)
  if (!last || last.recovery) return ''
  return last.failed.findLast(({ attempt }) => attempt.businessImpact)?.attempt.businessImpact ?? ''
}

/** Each measure with the requirements counted in it. */
export function regressionCounts(summary: RegressionSummary, failures: FailureHistory[]) {
  const names = new Map(
    failures.map(({ requirementId, reference, title }) => [requirementId, `${reference} ${title}`]),
  )
  const measures = [
    ['Outstanding', summary.outstandingRequirementIds],
    ['Restored', summary.restoredRequirementIds],
    ['Recurring', summary.recurringRequirementIds],
    ['Affected Essential', summary.affectedEssentialRequirementIds],
  ] as const
  return measures.map(([label, ids]) => ({
    label,
    requirements: ids.map((id) => names.get(id) ?? id),
  }))
}
