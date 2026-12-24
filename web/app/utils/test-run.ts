import type { Schemas } from '~/api/api-client'

export type TestRun = Schemas['TestRunView']
export type TestRunResult = Schemas['TestRunResultView']
export type TestRunCounts = Schemas['TestRunCounts']

/** The API's limits, see api/project/v1/test_run.proto. */
export const maxTestRunFiles = 200
export const maxTestRunTags = 20
export const maxTestRunRetries = 5

/** Wording for the codes that Test Runs can answer with. */
export const testRunErrors = {
  TEST_RUN_FINISHED: 'The Test Run is over already.',
}

interface TestRunMode {
  label: string
  description: string
  icon: string
  /** Where the Test Specs of the mode are, as in playwright.config.ts of a new Project. */
  folder: string
}

/** The modes that a user can launch. */
export const launchModes = {
  ui_headless: {
    label: 'Browser',
    description: 'Runs browser tests in the background. The fastest way to run them.',
    icon: 'i-lucide-app-window',
    folder: 'tests/browser',
  },
  ui_live: {
    label: 'Browser, visible',
    description: 'Runs browser tests in a real browser window, as a user has it.',
    icon: 'i-lucide-monitor-play',
    folder: 'tests/browser',
  },
  api_only: {
    label: 'API only',
    description: 'Runs API tests. No browser starts.',
    icon: 'i-lucide-braces',
    folder: 'tests/api',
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

/** The mode for a Test Spec in the folders that a new Project has. */
export function modeOfTestSpec(path: string): LaunchMode {
  return path.startsWith(`${launchModes.api_only.folder}/`) ? 'api_only' : 'ui_headless'
}

/** The Test Specs that a mode leaves out, because they are in the folder of another one. */
export function testSpecsOutsideMode(files: readonly string[], mode: LaunchMode): string[] {
  const { folder } = launchModes[mode]
  const otherFolders = Object.values(launchModes)
    .map((other) => other.folder)
    .filter((other) => other !== folder)
  return files.filter((file) => otherFolders.some((other) => file.startsWith(`${other}/`)))
}
