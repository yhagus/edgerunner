import type { Schemas } from '~/api/api-client'
import { criterionBody } from './business-requirement'

export type AcceptanceReview = Schemas['AcceptanceReview']
export type AcceptanceReviewSummary = Schemas['AcceptanceReviewSummary']
export type AcceptanceScope = Schemas['AcceptanceScope']
export type ScopeRequirement = Schemas['ScopeRequirement']
export type ScopeExclusion = Schemas['ScopeExclusion']

/** The API's limits, see api/project/v1/acceptance_review.proto. */
export const reviewLimits = {
  name: 200,
  label: 100,
  deliveryOrder: 10_000,
  exclusion: 2_000,
  requirementTitle: 200,
  requirementDescription: 10_000,
} as const

/** What places the delivery of a review among the others. */
export interface DeliveryInput {
  name: string
  releaseVersion: string
  phase: string
  /** Empty is the Project's main sequence. */
  deliverySequence: string
  deliveryOrder: number
}

/** What the form of a draft review edits. */
export interface DraftInput extends DeliveryInput {
  requirements: ScopeRequirement[]
  exclusions: ScopeExclusion[]
}

export function inputOfReview(review: AcceptanceReview): DraftInput {
  const { name, releaseVersion, phase, deliverySequence, deliveryOrder, scope } = review
  return {
    name,
    releaseVersion,
    phase,
    deliverySequence,
    deliveryOrder,
    requirements: scope.requirements.map((requirement) => ({
      ...requirement,
      criteria: requirement.criteria.map((criterion) => ({ ...criterion })),
    })),
    exclusions: scope.exclusions.map((exclusion) => ({ ...exclusion })),
  }
}

export function deliveryBody(input: DeliveryInput) {
  return {
    name: input.name.trim(),
    releaseVersion: input.releaseVersion.trim(),
    phase: input.phase.trim(),
    deliverySequence: input.deliverySequence.trim(),
    deliveryOrder: input.deliveryOrder,
  }
}

function draftBody(input: DraftInput) {
  return {
    ...deliveryBody(input),
    requirements: input.requirements.map(
      ({ requirementId, title, description, priority, criteria }) => ({
        requirementId,
        title: title.trim(),
        description,
        priority,
        criteria: criteria.map(criterionBody),
      }),
    ),
    exclusions: input.exclusions.map(({ requirementId, description }) => ({
      requirementId,
      description: description.trim(),
    })),
  }
}

/** The request that changes a draft. It names only what the user changed. */
export function draftChanges(
  before: DraftInput,
  after: DraftInput,
  draftVersion: number,
): Schemas['AcceptanceReviewServiceUpdateAcceptanceReviewBody'] {
  const from = draftBody(before)
  const to = draftBody(after)
  const isChanged = (name: keyof typeof to) =>
    JSON.stringify(from[name]) !== JSON.stringify(to[name])
  return {
    draftVersion,
    ...(isChanged('name') && { name: to.name }),
    ...(isChanged('releaseVersion') && { releaseVersion: to.releaseVersion }),
    ...(isChanged('phase') && { phase: to.phase }),
    ...(isChanged('deliverySequence') && { deliverySequence: to.deliverySequence }),
    ...(isChanged('deliveryOrder') && { deliveryOrder: to.deliveryOrder }),
    ...(isChanged('requirements') && { requirements: to.requirements }),
    ...(isChanged('exclusions') && { exclusions: to.exclusions }),
  }
}

/** Takes a requirement out of the scope and records it as left out. */
export function excludeRequirement(input: DraftInput, requirementId: string): DraftInput {
  const requirement = input.requirements.find((one) => one.requirementId === requirementId)
  if (!requirement) return input
  return {
    ...input,
    requirements: input.requirements.filter((one) => one !== requirement),
    exclusions: [
      ...input.exclusions,
      { requirementId, reference: requirement.reference, description: '' },
    ],
  }
}

/**
 * Selects from a previous review. Naming no requirement takes its whole scope,
 * which is the only way its exclusions come along.
 */
export function selectionFrom(sourceReviewId: string, chosen: string[], available: string[]) {
  const isEverything = available.every((id) => chosen.includes(id))
  return isEverything ? { sourceReviewId } : { sourceReviewId, requirementIds: chosen }
}

export function deliveryText({
  deliverySequence,
  deliveryOrder,
}: Pick<DeliveryInput, 'deliverySequence' | 'deliveryOrder'>): string {
  return `${deliverySequence || 'Main'}, ${deliveryOrder}`
}

export const reviewErrorMessages = {
  ACCEPTANCE_REVIEW_CHANGED:
    'This draft changed in the meantime. Reload the page, then make your change again.',
  ACCEPTANCE_REVIEW_CONFIRMED: 'The Agreed Scope is already confirmed, so it cannot be changed.',
}
