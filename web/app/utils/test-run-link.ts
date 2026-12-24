import type { LocationQuery, LocationQueryValue } from 'vue-router'
import type { RefOverrides } from './branch-mapping'
import { isLaunchMode } from './test-run'
import type { LaunchMode } from './test-run'

export interface ChosenAuthState {
  id: string
  label: string
}

/** What the launch form starts with. */
export interface TestRunDraft {
  environmentId?: string
  /** A Browser Auth State of the Target Environment. Its ID is empty after it was deleted. */
  authState?: ChosenAuthState | null
  mode?: LaunchMode
  /** Paths of Test Specs in the QA Assets. */
  files?: string[]
  /** With their @, such as `@smoke`. */
  tags?: string[]
  retries?: number
  isSlowMotion?: boolean
  /** Of the Target Environment. A Run Preset has none. */
  refOverrides?: RefOverrides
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

/** What launched a Test Run. */
interface TestRunOrigin {
  chatThreadId?: string
  runPresetId?: string
  scheduledRunId?: string
}

/** Links to the Test Runs of a Project, or only to those of one origin. */
export function testRunsLink(projectId: string, origin: TestRunOrigin = {}): Link {
  const { chatThreadId, runPresetId, scheduledRunId } = origin
  return {
    path: `/projects/${projectId}/test-runs`,
    ...(chatThreadId && { query: { thread: chatThreadId } }),
    ...(runPresetId && { query: { preset: runPresetId } }),
    ...(scheduledRunId && { query: { schedule: scheduledRunId } }),
  }
}

export function runPresetsLink(projectId: string): string {
  return `/projects/${projectId}/test-runs/presets`
}

/** Links to the form that edits a Run Preset. */
export function runPresetLink(projectId: string, presetId: string): string {
  return `${runPresetsLink(projectId)}/${presetId}`
}

export function scheduledRunsLink(projectId: string): string {
  return `/projects/${projectId}/test-runs/schedules`
}

/**
 * Links to the launch form, already filled in:
 *
 *     newTestRunLink(project.id, { mode: 'api_only', files: ['tests/api/cart.spec.ts'] })
 */
export function newTestRunLink(projectId: string, draft: TestRunDraft = {}): Link {
  return { path: `/projects/${projectId}/test-runs/new`, query: draftQuery(draft) }
}

/** Links to the form of a new Run Preset, already filled in. */
export function newRunPresetLink(projectId: string, draft: TestRunDraft = {}): Link {
  const { refOverrides: _ofOneRun, ...settings } = draft
  return { path: `${runPresetsLink(projectId)}/new`, query: draftQuery(settings) }
}

function draftQuery(draft: TestRunDraft): Record<string, string | string[]> {
  const { environmentId, authState, mode, files = [], tags = [], retries, isSlowMotion } = draft
  const refs = Object.entries(draft.refOverrides ?? {}).map(([id, name]) => `${id}:${name}`)
  return {
    ...(environmentId && { environment: environmentId }),
    ...(authState && { authState: authState.id, authStateLabel: authState.label }),
    ...(mode && { mode }),
    ...(files.length > 0 && { file: files }),
    ...(tags.length > 0 && { tag: tags }),
    ...(retries && { retries: String(retries) }),
    ...(isSlowMotion && { slow: 'true' }),
    ...(refs.length > 0 && { ref: refs }),
  }
}

/** Reads the draft from the query of a link. Ignores what makes no sense. */
export function testRunDraftOf(query: LocationQuery): TestRunDraft {
  const [environmentId] = textsOf(query.environment)
  const [authStateId = ''] = textsOf(query.authState)
  const [authStateLabel] = textsOf(query.authStateLabel)
  const [mode] = textsOf(query.mode)
  const retries = Number(textsOf(query.retries)[0])
  const refOverrides = refOverridesOf(textsOf(query.ref))
  return {
    ...(environmentId && { environmentId }),
    ...(authStateLabel && { authState: { id: authStateId, label: authStateLabel } }),
    ...(isLaunchMode(mode) && { mode }),
    files: textsOf(query.file),
    tags: textsOf(query.tag),
    ...(Number.isInteger(retries) && retries > 0 && { retries }),
    ...(textsOf(query.slow)[0] === 'true' && { isSlowMotion: true }),
    ...(Object.keys(refOverrides).length > 0 && { refOverrides }),
  }
}

/** Reads texts such as "<ID of a Tracked Repository>:feature/login". */
function refOverridesOf(texts: string[]): RefOverrides {
  const pairs = texts.map((text) => {
    const separator = text.indexOf(':')
    return [text.slice(0, Math.max(0, separator)), text.slice(separator + 1)] as const
  })
  return Object.fromEntries(pairs.filter(([id, name]) => id && name))
}

function textsOf(value: LocationQueryValue | LocationQueryValue[] | undefined): string[] {
  return [value].flat().filter((text): text is string => typeof text === 'string' && text !== '')
}
