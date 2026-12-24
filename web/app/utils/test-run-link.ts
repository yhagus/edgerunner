import type { LocationQuery, LocationQueryValue } from 'vue-router'
import { isLaunchMode } from './test-run'
import type { LaunchMode } from './test-run'

/** What the launch form starts with. */
export interface TestRunDraft {
  environmentId?: string
  mode?: LaunchMode
  /** Paths of Test Specs in the QA Assets. */
  files?: string[]
  /** With their @, such as `@smoke`. */
  tags?: string[]
  retries?: number
  isSlowMotion?: boolean
}

interface Link {
  path: string
  query?: Record<string, string | string[]>
}

export function testRunLink(projectId: string, runId: string): string {
  return `/projects/${projectId}/test-runs/${runId}`
}

export function testArtifactLink(projectId: string, runId: string, artifactId: string): string {
  return `${testRunLink(projectId, runId)}/artifacts/${artifactId}`
}

/** Links to the Test Runs of a Project, or only to those that a Chat Thread's agent launched. */
export function testRunsLink(projectId: string, filter: { chatThreadId?: string } = {}): Link {
  const { chatThreadId } = filter
  return {
    path: `/projects/${projectId}/test-runs`,
    ...(chatThreadId && { query: { thread: chatThreadId } }),
  }
}

/**
 * Links to the launch form, already filled in:
 *
 *     newTestRunLink(project.id, { mode: 'api_only', files: ['tests/api/cart.spec.ts'] })
 */
export function newTestRunLink(projectId: string, draft: TestRunDraft = {}): Link {
  const { environmentId, mode, files = [], tags = [], retries, isSlowMotion } = draft
  return {
    path: `/projects/${projectId}/test-runs/new`,
    query: {
      ...(environmentId && { environment: environmentId }),
      ...(mode && { mode }),
      ...(files.length > 0 && { file: files }),
      ...(tags.length > 0 && { tag: tags }),
      ...(retries && { retries: String(retries) }),
      ...(isSlowMotion && { slow: 'true' }),
    },
  }
}

/** Reads what `newTestRunLink` wrote. Ignores what makes no sense. */
export function testRunDraftOf(query: LocationQuery): TestRunDraft {
  const [environmentId] = textsOf(query.environment)
  const [mode] = textsOf(query.mode)
  const retries = Number(textsOf(query.retries)[0])
  return {
    ...(environmentId && { environmentId }),
    ...(isLaunchMode(mode) && { mode }),
    files: textsOf(query.file),
    tags: textsOf(query.tag),
    ...(Number.isInteger(retries) && retries > 0 && { retries }),
    ...(textsOf(query.slow)[0] === 'true' && { isSlowMotion: true }),
  }
}

function textsOf(value: LocationQueryValue | LocationQueryValue[] | undefined): string[] {
  return [value].flat().filter((text): text is string => typeof text === 'string' && text !== '')
}
