import type { LocationQuery } from 'vue-router'
import type { Schemas } from '~/api/api-client'
import { queryText } from './route-query'
import { maxTestRunFiles } from './test-run'
import type { TestRunDraft } from './test-run-link'
import { queryTags } from './test-tag'

export type IndexedTestSpec = Schemas['TestSpecView']

/** The API's limit for the text filter, see api/project/v1/scenario.proto. */
export const testSpecSearchLength = 200

/** What a Test Spec tests, by its folder below `tests/`. */
export const testSpecKinds = {
  browser: { label: 'Browser', icon: 'i-lucide-app-window' },
  api: { label: 'API', icon: 'i-lucide-braces' },
} as const

export type TestSpecKind = keyof typeof testSpecKinds

export function isTestSpecKind(value: unknown): value is TestSpecKind {
  return typeof value === 'string' && value in testSpecKinds
}

/** What the list of Test Specs is narrowed down to. */
export interface TestSpecFilter {
  kind?: TestSpecKind
  /** With their @. A Test Spec matches with a test that has one of them. */
  tags?: string[]
  /** Text in the path or the title of a test. */
  search?: string
}

/** Links to the Test Specs of a Project, or only to those that match. */
export function testSpecsLink(projectId: string, filter: TestSpecFilter = {}) {
  return { path: `/projects/${projectId}/qa-assets/test-specs`, query: testSpecQuery(filter) }
}

export function testSpecQuery({ kind, tags = [], search }: TestSpecFilter) {
  return {
    ...(kind && { kind }),
    ...(tags.length > 0 && { tag: tags }),
    ...(search && { search }),
  }
}

/** The parameters of the address that differ between two filters. */
export function testSpecChanges(shown: TestSpecFilter, wanted: TestSpecFilter) {
  const [before, after] = [testSpecQuery(shown), testSpecQuery(wanted)]
  const names = ['kind', 'tag', 'search'] as const
  const changed = names.filter((name) => String(before[name] ?? '') !== String(after[name] ?? ''))
  return Object.fromEntries(changed.map((name) => [name, after[name]]))
}

/** Reads what `testSpecQuery` wrote. Ignores what makes no sense. */
export function testSpecFilterOf(query: LocationQuery): TestSpecFilter {
  const kind = queryText(query.kind)
  const search = queryText(query.search)
  const tags = queryTags(query)
  return {
    ...(isTestSpecKind(kind) && { kind }),
    ...(tags.length > 0 && { tags }),
    ...(search && { search }),
  }
}

export function hasTestSpecFilter({ kind, tags = [], search }: TestSpecFilter): boolean {
  return Boolean(kind || tags.length > 0 || search)
}

/**
 * Whether only paths can say which tests a filter means. A mode covers the API
 * tests, but none covers the browser tests alone.
 */
export function needsPaths({ kind, search }: TestSpecFilter): boolean {
  return Boolean(search) || kind === 'browser'
}

/** A Test Run takes only so many paths. */
export function isTooLargeForTestRun(filter: TestSpecFilter, total: number): boolean {
  return needsPaths(filter) && total > maxTestRunFiles
}

/** What the launch form starts with, to run the tests that match. `paths` are those of all matches. */
export function sliceDraft(filter: TestSpecFilter, paths: string[]): TestRunDraft {
  return {
    mode: filter.kind === 'api' ? 'api_only' : 'ui_headless',
    tags: filter.tags,
    ...(needsPaths(filter) && { files: paths }),
  }
}
