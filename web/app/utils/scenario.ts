import type { LocationQuery, LocationQueryValue } from 'vue-router'
import type { Schemas } from '~/api/api-client'

export type Scenario = Schemas['ScenarioView']
export type ScenarioCase = Schemas['ScenarioCase']
export type IndexedTestSpec = Schemas['TestSpecView']

/** The API's limit for the text filter, see api/project/v1/scenario.proto. */
export const scenarioSearchLength = 200

/** How a Scenario classifies its cases, in the order of the glossary. */
export const caseClassifications = {
  positive: { label: 'Positive', color: 'success' },
  negative: { label: 'Negative', color: 'error' },
  edge: { label: 'Edge', color: 'warning' },
  security: { label: 'Security', color: 'info' },
} as const

export type CaseClassification = keyof typeof caseClassifications

export function isCaseClassification(value: unknown): value is CaseClassification {
  return typeof value === 'string' && value in caseClassifications
}

export interface CaseGroup {
  /** Left out for cases without a known classification. */
  classification?: CaseClassification
  cases: ScenarioCase[]
}

/** Puts the cases of a Scenario together by their classification, unclassified ones last. */
export function groupCases(cases: ScenarioCase[]): CaseGroup[] {
  const known = Object.keys(caseClassifications).filter(isCaseClassification)
  return [...known, undefined]
    .map((classification) => ({
      classification,
      cases: cases.filter((item) => item.classification === (classification ?? '')),
    }))
    .filter((group) => group.cases.length > 0)
}

const scenarioProblems: Record<string, string> = {
  no_title: 'It has no title. Start the file with a heading such as “# Checkout”.',
  unclassified_cases:
    'Some cases have no classification. End their headings with (positive), (negative), (edge) or (security).',
  truncated: 'It has more than 200 cases, and only the first 200 are listed.',
  unreadable:
    'It could not be read: it is not text, larger than 1 MiB, or the Project has too much.',
}

const testSpecProblems: Record<string, string> = {
  no_tests: 'No test was found in it.',
  computed_titles: 'Its code puts titles together, so tags in them can be missing here.',
  computed_tags: 'Its code puts tags together, so some can be missing here.',
  unusable_tags: 'A tag has characters that a Test Run does not accept.',
  truncated: 'It has more than 200 tests.',
  unreadable: 'It could not be read.',
}

/** Says in plain words what the index could not read of a Scenario. */
export function scenarioProblemTexts(problems: string[]): string[] {
  return problems.map((code) => scenarioProblems[code] ?? 'It could not be read completely.')
}

/** The same for a Test Spec. */
export function testSpecProblemTexts(problems: string[]): string[] {
  return problems.map((code) => testSpecProblems[code] ?? 'It could not be read completely.')
}

/** What the list of Scenarios is narrowed down to. */
export interface ScenarioFilter {
  classification?: CaseClassification
  /** With their @. A Scenario matches with a Test Spec that has one of them. */
  tags?: string[]
  /** Text in the path, the title or a case. */
  search?: string
}

/** Links to the Scenarios of a Project, or only to those that match. */
export function scenariosLink(projectId: string, filter: ScenarioFilter = {}) {
  return { path: `/projects/${projectId}/qa-assets/scenarios`, query: scenarioQuery(filter) }
}

export function scenarioQuery({ classification, tags = [], search }: ScenarioFilter) {
  return {
    ...(classification && { classification }),
    ...(tags.length > 0 && { tag: tags }),
    ...(search && { search }),
  }
}

/** Reads what `scenarioQuery` wrote. Ignores what makes no sense. */
export function scenarioFilterOf(query: LocationQuery): ScenarioFilter {
  const [classification] = textsOf(query.classification)
  const [search] = textsOf(query.search)
  const tags = textsOf(query.tag).filter((tag) => tag.startsWith('@'))
  return {
    ...(isCaseClassification(classification) && { classification }),
    ...(tags.length > 0 && { tags }),
    ...(search && { search }),
  }
}

function textsOf(value: LocationQueryValue | LocationQueryValue[] | undefined): string[] {
  return [value].flat().filter((text): text is string => typeof text === 'string' && text !== '')
}
