import type { Schemas } from '~/api/api-client'
import type { AcceptanceReview, ScopeRequirement } from './acceptance-review'
import { criterionBody } from './business-requirement'

export type ScopeChange = Schemas['ScopeChange']
export type ScopeDifference = Schemas['ScopeDifference']
export type ScopeDecisionOutcome = 'approved' | 'rejected'

/** The API's limits, see api/project/v1/acceptance_review.proto. */
export const scopeChangeLimits = {
  reason: 2_000,
  person: 200,
  responsiblePeople: 20,
  evidence: 10_000,
} as const

export type ChangeAction = 'keep' | 'revise' | 'remove'

/** What a proposal does to one requirement of the current scope. */
export interface RequirementChoice {
  action: ChangeAction
  /** The requirement as it is to be, used when it is revised. */
  wording: ScopeRequirement
}

/** What the form of a Scope Change edits. */
export interface ProposalInput {
  reason: string
  representative: string
  /** One name per line. */
  responsiblePeople: string
  /** A date as YYYY-MM-DD. */
  raisedOn: string
  /** In the order of the requirements of the current scope. */
  requirements: RequirementChoice[]
  /** Library requirements to add. */
  additions: string[]
}

const twoDigits = (part: number) => String(part).padStart(2, '0')

/** Today's date where the user is, as YYYY-MM-DD. */
export function today(now = new Date()): string {
  return `${now.getFullYear()}-${twoDigits(now.getMonth() + 1)}-${twoDigits(now.getDate())}`
}

/**
 * The proposal form of a review. A change that the proposal supersedes fills it
 * in, as far as it still applies to the current scope.
 */
export function inputOfProposal(
  review: AcceptanceReview,
  raisedOn: string,
  superseded?: ScopeChange,
): ProposalInput {
  const differences = superseded?.changes ?? []
  const inScope = new Set(review.scope.requirements.map(({ requirementId }) => requirementId))
  return {
    reason: superseded?.reason ?? '',
    representative: superseded?.representative ?? '',
    responsiblePeople: superseded?.responsiblePeople.join('\n') ?? '',
    raisedOn,
    requirements: review.scope.requirements.map((current) => choiceFor(current, differences)),
    additions: differences.flatMap(({ before, after }) =>
      !before && after && !inScope.has(after.requirementId) ? [after.requirementId] : [],
    ),
  }
}

function choiceFor(current: ScopeRequirement, differences: ScopeDifference[]): RequirementChoice {
  const difference = differences.find(
    ({ before }) => before?.requirementId === current.requirementId,
  )
  const action = !difference ? 'keep' : difference.after ? 'revise' : 'remove'
  const source = difference?.after ?? current
  // The API refuses a criterion ID that the requirement does not have.
  const known = new Set(current.criteria.map(({ id }) => id))
  return {
    action,
    wording: {
      ...current,
      title: source.title,
      description: source.description,
      priority: source.priority,
      criteria: source.criteria.map((criterion) => ({
        ...criterion,
        id: known.has(criterion.id) ? criterion.id : '',
      })),
    },
  }
}

function wordingOf({ requirementId, title, description, priority, criteria }: ScopeRequirement) {
  return {
    requirementId,
    title: title.trim(),
    description: description.trim(),
    priority,
    criteria: criteria.map(criterionBody),
  }
}

/** The places in the form of the requirements that are sent as revisions. */
function revisedPlaces(input: ProposalInput, review: AcceptanceReview): number[] {
  return input.requirements.flatMap(({ action, wording }, place) => {
    const current = review.scope.requirements[place]
    const isReworded =
      action === 'revise' &&
      current !== undefined &&
      JSON.stringify(wordingOf(wording)) !== JSON.stringify(wordingOf(current))
    return isReworded ? [place] : []
  })
}

export function proposalBody(
  input: ProposalInput,
  review: AcceptanceReview,
  supersedesId = '',
): Schemas['AcceptanceReviewServiceProposeScopeChangeBody'] {
  const revised = new Set(revisedPlaces(input, review))
  return {
    agreementRevision: review.agreementRevision,
    reason: input.reason.trim(),
    representative: input.representative.trim(),
    responsiblePeople: namesOf(input.responsiblePeople),
    raisedOn: input.raisedOn,
    additions: input.additions,
    removals: input.requirements
      .filter(({ action }) => action === 'remove')
      .map(({ wording }) => wording.requirementId),
    revisions: input.requirements
      .filter((_, place) => revised.has(place))
      .map(({ wording }) => wordingOf(wording)),
    supersedesId,
  }
}

export function namesOf(lines: string): string[] {
  return lines
    .split('\n')
    .map((name) => name.trim())
    .filter(Boolean)
}

/** Where the form shows the error that the API gives for a request field. */
export function proposalErrorName(
  field: string,
  input: ProposalInput,
  review: AcceptanceReview,
): string {
  if (field.startsWith('responsiblePeople.')) return 'responsiblePeople'
  const revision = /^revisions\.(\d+)(.*)$/.exec(field)
  if (!revision) return field
  const [, index, rest] = revision
  return `requirements.${revisedPlaces(input, review)[Number(index)]}.wording${rest}`
}

const statuses = {
  pending: { label: 'Pending approval', color: 'warning' },
  outdated: { label: 'Outdated', color: 'error' },
  approved: { label: 'Approved', color: 'success' },
  rejected: { label: 'Rejected', color: 'neutral' },
  superseded: { label: 'Superseded', color: 'neutral' },
} as const

function isStatus(status: string): status is keyof typeof statuses {
  return status in statuses
}

export function changeStatus({ status, outdated }: Pick<ScopeChange, 'status' | 'outdated'>) {
  if (outdated) return statuses.outdated
  return isStatus(status) ? statuses[status] : { label: status, color: 'neutral' as const }
}

export const scopeChangeErrorMessages = {
  SCOPE_CHANGE_DECIDED: 'This Scope Change is no longer pending. Somebody decided or replaced it.',
  SCOPE_CHANGE_OUTDATED:
    'The Agreed Scope changed in the meantime. Propose the change again against the current scope.',
  ACCEPTANCE_REVIEW_NOT_CONFIRMED: 'Confirm the Agreed Scope before proposing changes to it.',
}
