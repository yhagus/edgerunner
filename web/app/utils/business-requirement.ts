import type { Schemas } from '~/api/api-client'

export type BusinessArea = Schemas['BusinessArea']
export type BusinessRequirement = Schemas['BusinessRequirement']
export type AcceptanceCriterion = Schemas['AcceptanceCriterion']

/** The most important one first. */
export const businessPriorities = {
  essential: { label: 'Essential', color: 'error', icon: 'i-lucide-chevrons-up' },
  important: { label: 'Important', color: 'warning', icon: 'i-lucide-equal' },
  desirable: { label: 'Desirable', color: 'neutral', icon: 'i-lucide-chevron-down' },
} as const

export type BusinessPriority = keyof typeof businessPriorities

export function isBusinessPriority(priority: unknown): priority is BusinessPriority {
  return typeof priority === 'string' && priority in businessPriorities
}

/** What the form of a Business Requirement edits. */
export interface RequirementInput {
  businessAreaId: string
  /** Chosen only when the requirement is created. Empty generates one. */
  reference: string
  title: string
  description: string
  /** Empty until the user chooses one. */
  priority: string
  /** A new criterion has an empty ID. */
  criteria: AcceptanceCriterion[]
}

export function emptyRequirement(businessAreaId = ''): RequirementInput {
  return {
    businessAreaId,
    reference: '',
    title: '',
    description: '',
    priority: '',
    criteria: [],
  }
}

export function inputOfRequirement(requirement: BusinessRequirement): RequirementInput {
  const { businessAreaId, reference, title, description, priority, criteria } = requirement
  return {
    businessAreaId,
    reference,
    title,
    description,
    priority,
    criteria: criteria.map((criterion) => ({ ...criterion })),
  }
}

/** The API ignores the wording revision of a request, which its type still asks for. */
export function criterionBody({ id, text, mandatory }: AcceptanceCriterion): AcceptanceCriterion {
  return { id, text: text.trim(), mandatory, wordingRevision: 0 }
}

export function newRequirementBody(input: RequirementInput) {
  const { businessAreaId, reference, title, description, priority, criteria } = input
  return {
    businessAreaId,
    reference: reference.trim(),
    title: title.trim(),
    description,
    priority,
    criteria: criteria.map(criterionBody),
  } satisfies Schemas['BusinessRequirementServiceCreateBusinessRequirementBody']
}

/** The request that changes a Business Requirement. It names only what the user changed. */
export function requirementChanges(
  before: RequirementInput,
  after: RequirementInput,
): Schemas['BusinessRequirementServiceUpdateBusinessRequirementBody'] {
  const from = newRequirementBody(before)
  const to = newRequirementBody(after)
  const isChanged = (name: keyof typeof to) =>
    JSON.stringify(from[name]) !== JSON.stringify(to[name])
  return {
    ...(isChanged('businessAreaId') && { businessAreaId: to.businessAreaId }),
    ...(isChanged('title') && { title: to.title }),
    ...(isChanged('description') && { description: to.description }),
    ...(isChanged('priority') && { priority: to.priority }),
    ...(isChanged('criteria') && { criteria: to.criteria }),
  }
}
