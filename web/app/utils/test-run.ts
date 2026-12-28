import type { Schemas } from '~/api/api-client'

export type TestRun = Schemas['TestRunView']
export type TestRunResult = Schemas['TestRunResultView']
export type TestRunCounts = Schemas['TestRunCounts']

/** The API's limits, see api/project/v1/test_run.proto. */
export const maxTestRunFiles = 200
export const maxTestRunTags = 20
export const maxTestRunRetries = 5

/** How long a browser in slow motion waits before each action. The API recommends this. */
export const slowMotionMilliseconds = 500
export const maxSlowMotionMilliseconds = 2000

/** Wording for the codes that Test Runs can answer with. */
export const testRunErrors = {
  TEST_RUN_FINISHED: 'The Test Run is over already.',
}

interface TestRunMode {
  label: string
  description: string
  icon: string
}

/** The folders of the starter playwright.config.ts. A Project can have others. */
const browserFolder = 'tests/browser'
export const apiFolder = 'tests/api'

/**
 * The modes that a user can launch. runner/playwright/playwright.config.ts
 * says what each of them runs.
 */
export const launchModes = {
  ui_headless: {
    label: 'Browser',
    description: 'Runs browser and API tests, with the browser in the background.',
    icon: 'i-lucide-app-window',
  },
  ui_live: {
    label: 'Browser, visible',
    description: 'Runs the same tests one at a time, in a real browser window.',
    icon: 'i-lucide-monitor-play',
  },
  api_only: {
    label: 'API only',
    description: `Runs only the tests in ${apiFolder}. No browser starts.`,
    icon: 'i-lucide-braces',
  },
} as const satisfies Record<string, TestRunMode>

export type LaunchMode = keyof typeof launchModes

export function isLaunchMode(mode: unknown): mode is LaunchMode {
  return typeof mode === 'string' && mode in launchModes
}

const exploratoryMode = { label: 'Exploration by the agent', icon: 'i-lucide-compass' }

export function testRunMode(mode: string): Pick<TestRunMode, 'label' | 'icon'> {
  return isLaunchMode(mode) ? launchModes[mode] : exploratoryMode
}

export const testRunStatuses = {
  queued: { label: 'Queued', color: 'neutral', icon: 'i-lucide-clock' },
  running: { label: 'Running', color: 'info', icon: 'i-lucide-loader-circle' },
  passed: { label: 'Passed', color: 'success', icon: 'i-lucide-check' },
  failed: { label: 'Failed', color: 'error', icon: 'i-lucide-x' },
  cancelled: { label: 'Cancelled', color: 'neutral', icon: 'i-lucide-ban' },
  timed_out: { label: 'Timed out', color: 'warning', icon: 'i-lucide-timer-off' },
  error: { label: 'Could not finish', color: 'warning', icon: 'i-lucide-circle-alert' },
} as const

export type TestRunStatus = keyof typeof testRunStatuses

export function isTestRunStatus(status: unknown): status is TestRunStatus {
  return typeof status === 'string' && status in testRunStatuses
}

export const testResultStatuses = {
  running: { label: 'Running', color: 'info', icon: 'i-lucide-loader-circle' },
  failed: { label: 'Failed', color: 'error', icon: 'i-lucide-x' },
  flaky: { label: 'Flaky', color: 'warning', icon: 'i-lucide-shuffle' },
  passed: { label: 'Passed', color: 'success', icon: 'i-lucide-check' },
  skipped: { label: 'Skipped', color: 'neutral', icon: 'i-lucide-minus' },
  interrupted: { label: 'Interrupted', color: 'neutral', icon: 'i-lucide-circle-slash' },
} as const

export type TestResultStatus = keyof typeof testResultStatuses

export function isTestResultStatus(status: unknown): status is TestResultStatus {
  return typeof status === 'string' && status in testResultStatuses
}

/** Whether a Test Run can still change. */
export function isActiveTestRun({ status }: Pick<TestRun, 'status'>): boolean {
  return status === 'queued' || status === 'running'
}

/**
 * Tells a user who controls a live Test Run in their place. Returns undefined if
 * it is theirs, or over: then nothing is left to control.
 */
export function testRunControlNote(
  { launchedBy, status }: Pick<TestRun, 'launchedBy' | 'status'>,
  userId: string | undefined,
): string | undefined {
  if (!isActiveTestRun({ status })) return undefined
  if (!launchedBy) return 'It has no owner, so it is read-only.'
  if (launchedBy.id === userId) return undefined
  return `Only its owner, ${launchedBy.name}, can control it.`
}

/** How many tests have ended, whatever came out. */
export function endedTests({ passed, failed, skipped, flaky }: TestRunCounts): number {
  return passed + failed + skipped + flaky
}

/** Names what a Test Run covers: "All tests", "Tests tagged @smoke", "2 Test Specs". */
export function testRunSelection({ files, tags }: Pick<TestRun, 'files' | 'tags'>): string {
  const [firstFile] = files
  const place = files.length > 1 ? `${files.length} Test Specs` : firstFile
  if (tags.length === 0) return place ?? 'All tests'
  const tagged = `tagged ${tags.join(' or ')}`
  return place ? `${place}, ${tagged}` : `Tests ${tagged}`
}

/** Whether Playwright finds tests in a file with this name. */
export function isTestSpec(path: string): boolean {
  return /\.(spec|test)\.[cm]?[jt]sx?$/.test(path)
}

/** Whether a Test Spec is one of the API tests, which need no browser. */
export function isApiTestSpec(path: string): boolean {
  return path.startsWith(`${apiFolder}/`)
}

/** Where to look first for the Test Specs of a mode. */
export function folderOfMode(mode: LaunchMode): string {
  return mode === 'api_only' ? apiFolder : browserFolder
}
