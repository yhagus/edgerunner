import type { TestRun } from './test-run'
import type { LocationQuery } from 'vue-router'
import type { BranchOverrides } from './branch-mapping'
import { queryText, queryTexts } from './route-query'
import { captureChoicesOf } from './run-preset'
import type { CaptureChoices } from './run-preset'
import { isLaunchMode, maxSlowMotionMilliseconds } from './test-run'
import type { LaunchMode } from './test-run'

export interface ChosenAuthState {
  id: string
  label: string
}

/** What the launch form starts with. */
export interface TestRunDraft {
  targetEnvironmentId?: string
  /** Tells the user which one they have to replace, if it no longer exists. */
  targetEnvironmentName?: string
  /** A Browser Auth State of the Target Environment. Its ID is empty after it was deleted. */
  authState?: ChosenAuthState | null
  mode?: LaunchMode
  /** Paths of Test Specs in the QA Assets. */
  files?: string[]
  /** With their @, such as `@smoke`. */
  tags?: string[]
  retries?: number
  /** How long a browser that people can watch waits before each action. */
  slowMotionMs?: number
  capture?: CaptureChoices
  /** Of the Target Environment. A Run Preset has none. */
  branchOverrides?: BranchOverrides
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
  const { branchOverrides: _ofOneRun, ...settings } = draft
  return { path: `${runPresetsLink(projectId)}/new`, query: draftQuery(settings) }
}

function draftQuery(draft: TestRunDraft): Record<string, string | string[]> {
  const {
    targetEnvironmentId,
    targetEnvironmentName,
    authState,
    mode,
    files = [],
    tags = [],
    retries,
    slowMotionMs,
    capture,
  } = draft
  const refs = Object.entries(draft.branchOverrides ?? {}).map(([id, name]) => `${id}:${name}`)
  return {
    ...(targetEnvironmentId && { environment: targetEnvironmentId }),
    ...(targetEnvironmentName && { environmentName: targetEnvironmentName }),
    ...(authState && { authState: authState.id, authStateLabel: authState.label }),
    ...(mode && { mode }),
    ...(files.length > 0 && { file: files }),
    ...(tags.length > 0 && { tag: tags }),
    ...(retries && { retries: String(retries) }),
    ...(slowMotionMs && { slow: String(slowMotionMs) }),
    ...capture,
    ...(refs.length > 0 && { ref: refs }),
  }
}

/** Reads the draft from the query of a link. Ignores what makes no sense. */
export function testRunDraftOf(query: LocationQuery): TestRunDraft {
  const targetEnvironmentId = queryText(query.environment)
  const targetEnvironmentName = queryText(query.environmentName)
  const authStateId = queryText(query.authState) ?? ''
  const authStateLabel = queryText(query.authStateLabel)
  const mode = queryText(query.mode)
  const retries = Number(queryText(query.retries))
  const slowMotionMs = Number(queryText(query.slow))
  const capture = captureOf(query)
  const branchOverrides = branchOverridesOf(queryTexts(query.ref))
  return {
    ...(targetEnvironmentId && { targetEnvironmentId }),
    ...(targetEnvironmentName && { targetEnvironmentName }),
    ...(authStateLabel && { authState: { id: authStateId, label: authStateLabel } }),
    ...(isLaunchMode(mode) && { mode }),
    files: queryTexts(query.file),
    tags: queryTexts(query.tag),
    ...(Number.isInteger(retries) && retries > 0 && { retries }),
    ...(isSlowMotion(slowMotionMs) && { slowMotionMs }),
    ...(capture && { capture }),
    ...(Object.keys(branchOverrides).length > 0 && { branchOverrides }),
  }
}

function isSlowMotion(milliseconds: number): boolean {
  return (
    Number.isInteger(milliseconds) && milliseconds > 0 && milliseconds <= maxSlowMotionMilliseconds
  )
}

function captureOf(query: LocationQuery): CaptureChoices | undefined {
  const capture = captureChoicesOf({
    trace: queryText(query.trace),
    video: queryText(query.video),
    screenshots: queryText(query.screenshots),
  })
  const isDefault = Object.values(capture).every((choice) => choice === 'project_default')
  return isDefault ? undefined : capture
}

/** Reads texts such as "<ID of a Tracked Repository>:feature/login". */
function branchOverridesOf(texts: string[]): BranchOverrides {
  const pairs = texts.map((text) => {
    const separator = text.indexOf(':')
    return [text.slice(0, Math.max(0, separator)), text.slice(separator + 1)] as const
  })
  return Object.fromEntries(pairs.filter(([id, name]) => id && name))
}

/** What the form starts with. An exploration by the agent cannot be launched there. */
export function draftForRerun(run: TestRun): TestRunDraft | undefined {
  const { mode, environment, authState, files, tags, retries, slowMotionMs, refs } = run
  const capture = captureChoicesOf(run.capture)
  if (!isLaunchMode(mode)) return undefined
  const branchOverrides = Object.fromEntries(
    refs
      .filter(({ source }) => source === 'override')
      .map(({ repositoryId, ref: name }) => [repositoryId, name]),
  )
  const settings = { authState, files, tags, retries, slowMotionMs, capture, branchOverrides }
  return {
    mode,
    targetEnvironmentId: environment.id,
    targetEnvironmentName: environment.name,
    ...settings,
  }
}
