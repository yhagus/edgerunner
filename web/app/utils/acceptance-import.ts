import type { Schemas } from '~/api/api-client'
import { formErrors } from '~/api/api-error'
import { criterionBody } from './business-requirement'
import type { AcceptanceCriterion } from './business-requirement'

export type AcceptanceImport = Schemas['AcceptanceImport']
export type AcceptanceImportSummary = Schemas['AcceptanceImportSummary']
export type AcceptanceSuggestion = Schemas['AcceptanceSuggestion']

/** The API's limits, see api/project/v1/acceptance_import.proto. */
export const importLimits = {
  businessArea: 100,
  reference: 64,
  title: 200,
  description: 10_000,
  exclusion: 2_000,
} as const

/** What the user edits of a pending suggestion, and whether to add it. */
export interface SuggestionInput {
  suggestionId: string
  kind: 'requirement' | 'exclusion'
  isSelected: boolean
  businessArea: string
  reference: string
  title: string
  description: string
  /** Empty until the user chooses one. */
  priority: string
  criteria: AcceptanceCriterion[]
}

function inputOf(suggestion: AcceptanceSuggestion): SuggestionInput {
  const { id, kind, businessArea, reference, title, description, priority, criteria } = suggestion
  return {
    suggestionId: id,
    kind: kind === 'exclusion' ? 'exclusion' : 'requirement',
    isSelected: false,
    businessArea,
    reference,
    title,
    description,
    priority,
    criteria: criteria.map((criterion) => ({ ...criterion })),
  }
}

/** The form of the undecided suggestions. It keeps what the user did in `previous`. */
export function suggestionInputs(
  suggestions: AcceptanceSuggestion[],
  previous: SuggestionInput[] = [],
): SuggestionInput[] {
  return suggestions
    .filter(({ status }) => status === 'pending')
    .map(
      (suggestion) =>
        previous.find(({ suggestionId }) => suggestionId === suggestion.id) ?? inputOf(suggestion),
    )
}

function selectedOf(inputs: SuggestionInput[], kind: SuggestionInput['kind']) {
  return inputs.filter((input) => input.isSelected && input.kind === kind)
}

/** The part of the apply request that names the selected suggestions. */
export function applySelection(inputs: SuggestionInput[]) {
  return {
    requirements: selectedOf(inputs, 'requirement').map((input) => ({
      suggestionId: input.suggestionId,
      businessArea: input.businessArea.trim(),
      reference: input.reference.trim(),
      title: input.title.trim(),
      description: input.description,
      priority: input.priority,
      criteria: input.criteria.map(criterionBody),
    })),
    exclusions: selectedOf(inputs, 'exclusion').map(({ suggestionId, description }) => ({
      suggestionId,
      description: description.trim(),
    })),
  } satisfies Schemas['AcceptanceImportServiceApplyAcceptanceImportBody']
}

/**
 * The API names a refused field by its place in the request, such as
 * `requirements.0.title`. This finds it in the form.
 */
export function applyErrors(error: unknown, inputs: SuggestionInput[]) {
  const sent = {
    requirements: selectedOf(inputs, 'requirement'),
    exclusions: selectedOf(inputs, 'exclusion'),
  }
  return formErrors(error).map(({ name, message }) => {
    const [list, place, ...field] = name.split('.')
    if (list !== 'requirements' && list !== 'exclusions') return { name, message }
    const input = sent[list][Number(place)]
    if (!input) return { name, message }
    return { name: ['suggestions', inputs.indexOf(input), ...field].join('.'), message }
  })
}

export const importErrorMessages = {
  ACCEPTANCE_IMPORT_CHANGED:
    'Some of these suggestions were decided in the meantime. Reload the page.',
  ACCEPTANCE_REVIEW_CHANGED: 'This draft changed in the meantime. Add the selection again.',
  ACCEPTANCE_REVIEW_CONFIRMED:
    'The Agreed Scope of this review is confirmed. Choose a draft review.',
  REQUIREMENT_REFERENCE_TAKEN:
    'A requirement in the library already has one of these references. Change it, or leave it empty.',
}

export const missingFieldLabels: Record<string, string> = {
  source: 'source',
  businessArea: 'Business Area',
  reference: 'reference',
  priority: 'priority',
  criteria: 'mandatory criterion',
}

export const duplicateReferenceTexts: Record<string, string> = {
  library: 'A requirement in the library already has this reference.',
  import: 'Another suggestion here has this reference.',
}

/** The API's limit, see api/chat/v1/chat_thread.proto. */
const threadTitleLength = 200

const instructions = `Prepare an acceptance review from the attached files. Record what you find with the tool propose_acceptance_requirements: Business Requirements with their Business Area, reference, priority and criteria, and what is left out as exclusions.
Mark as documented only what the files state, and as inferred what you derive from how the product behaves. Name the file and section or row as the source. Never make up a reference.`

/** The Chat Thread title and first prompt that have the agent read the attached files. */
export function preparationRequest(fileNames: string[], guidance: string) {
  const extra = guidance.trim()
  return {
    title: `Acceptance review: ${fileNames.join(', ')}`.slice(0, threadTitleLength),
    prompt: extra ? `${instructions}\n\n${extra}` : instructions,
  }
}
