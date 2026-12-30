import type { Schemas } from '~/api/api-client'

export type Decisions = Schemas['Decisions']
export type ResponsibilityAssignment = Schemas['ResponsibilityAssignment']
export type AcceptanceDecision = Schemas['AcceptanceDecision']

export const overallStatuses = {
  changes_required: { label: 'Changes required', color: 'error' },
  decision_deferred: { label: 'Decision deferred', color: 'warning' },
  awaiting_outstanding_decisions: {
    label: 'Awaiting outstanding decisions',
    color: 'neutral',
  },
  accepted_with_conditions: {
    label: 'Accepted with conditions',
    color: 'warning',
  },
  accepted: { label: 'Accepted', color: 'success' },
} as const

export const decisionOutcomes = {
  accepted: overallStatuses.accepted,
  accepted_with_conditions: overallStatuses.accepted_with_conditions,
  changes_required: overallStatuses.changes_required,
  decision_deferred: overallStatuses.decision_deferred,
} as const

export const responsibilities = {
  decision_maker: 'Decision Maker (mandatory)',
  advisory_reviewer: 'Advisory reviewer',
  business_reviewer: 'Business Reviewer',
  delivery_representative: 'Delivery Representative',
  business_representative: 'Business representative',
} as const

export type Responsibility = keyof typeof responsibilities

/** Whether a decision counts, and if not, why it was set aside. */
export const decisionStates = {
  current: { label: 'Current', color: 'info' },
  superseded: { label: 'Superseded', color: 'neutral' },
  earlier_agreement: { label: 'Earlier agreement', color: 'warning' },
  revoked: { label: 'Responsibility revoked', color: 'neutral' },
  out_of_scope: { label: 'Out of scope', color: 'neutral' },
} as const

export const decisionErrorMessages = {
  RESPONSIBILITY_ASSIGNED: 'This person already holds that responsibility there.',
  ACCEPTANCE_DECISION_OUTDATED:
    'The Agreed Scope changed in the meantime. Ask the Decision Maker to reconsider, then try again.',
  ACCEPTANCE_REVIEW_NOT_CONFIRMED: 'Confirm the Agreed Scope before recording decisions.',
}

export function decisionOutcomeLabel(outcome: string): string {
  return isDecisionOutcome(outcome) ? decisionOutcomes[outcome].label : outcome
}

function isDecisionOutcome(value: string): value is keyof typeof decisionOutcomes {
  return value in decisionOutcomes
}

export function responsibilityLabel(responsibility: string): string {
  return isResponsibility(responsibility) ? responsibilities[responsibility] : responsibility
}

function isResponsibility(value: string): value is Responsibility {
  return value in responsibilities
}

export function areaLabel({ businessAreaName }: { businessAreaName: string }): string {
  return businessAreaName || 'Whole review'
}

/** Whether a person with this assignment gives Acceptance Decisions that can be recorded now. */
export function canDecide({
  responsibility,
  revokedAt,
  inScope,
}: ResponsibilityAssignment): boolean {
  const decides = responsibility === 'decision_maker' || responsibility === 'advisory_reviewer'
  return decides && !revokedAt && inScope
}

export function decisionState(
  decision: AcceptanceDecision,
  { agreementRevision, assignments, decisions }: Decisions,
): keyof typeof decisionStates {
  const assignment = assignments.find(({ id }) => id === decision.assignmentId)
  if (decisions.some(({ supersedesId }) => supersedesId === decision.id)) return 'superseded'
  if (assignment?.revokedAt) return 'revoked'
  if (assignment && !assignment.inScope) return 'out_of_scope'
  return decision.agreementRevision < agreementRevision ? 'earlier_agreement' : 'current'
}
