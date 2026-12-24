import * as v from 'valibot'
import { plainText } from './plain-text'
import type { Takeover } from './takeover'
import type { TestRunCounts } from './test-run'

const counts = v.object({
  total: v.number(),
  passed: v.number(),
  failed: v.number(),
  skipped: v.number(),
  flaky: v.number(),
})
const attempt = { id: v.string(), title: v.string(), file: v.string(), line: v.number() }

// Mirrors the comment at the top of api/project/v1/test_run.proto. The API's
// specification does not describe the events of a stream. Only what the
// dashboard uses is here.
const eventSchemas = [
  v.object({ type: v.literal('waiting_for_runner'), since: v.string() }),
  v.object({ type: v.literal('run_started'), startedAt: v.string() }),
  v.object({ type: v.literal('tests_found'), total: v.number() }),
  v.object({ type: v.literal('test_started'), ...attempt }),
  v.object({ type: v.literal('test_finished'), id: v.string(), counts }),
  v.object({
    type: v.literal('log'),
    lines: v.array(v.object({ text: v.string(), stderr: v.boolean() })),
    /** Lines that only the Test Artifact run.log has. */
    skipped: v.number(),
  }),
  /** The browser of the run can be watched from now on, or no longer. */
  v.object({ type: v.literal('preview'), state: v.string() }),
  /** Somebody took or lost control of the browser, or its automation stopped or went on. */
  v.object({
    type: v.literal('takeover'),
    holder: v.nullable(v.object({ userId: v.string(), name: v.string(), claimedAt: v.string() })),
    automation: v.string(),
    ended: v.nullable(v.object({ reason: v.string(), userId: v.string(), name: v.string() })),
  }),
  v.object({ type: v.literal('artifacts_saving') }),
  v.object({ type: v.literal('run_finished') }),
] as const
const eventSchema = v.variant('type', eventSchemas)

/** Something that happened in a Test Run. */
export type TestRunEvent = v.InferOutput<typeof eventSchema>

export const testRunEventTypes = eventSchemas.map(({ entries }) => entries.type.literal)
export const finalTestRunEventTypes: TestRunEvent['type'][] = ['run_finished']

/** Reads an event of the stream, or returns undefined for one that is not known here. */
export function testRunEventOf(type: string, data: unknown): TestRunEvent | undefined {
  if (typeof data !== 'object') return undefined
  const { success, output } = v.safeParse(eventSchema, { ...data, type })
  return success ? output : undefined
}

export interface TestRunLogLine {
  /** Counts the lines from 0. */
  number: number
  text: string
  /** `gap` stands for lines that are missing. */
  source: 'stdout' | 'stderr' | 'gap'
}

/** What the live events told so far about a Test Run. */
export interface TestRunProgress {
  waitingForRunnerSince?: string
  startedAt?: string
  counts?: TestRunCounts
  /** `starting`, `live` or `ended`. */
  preview?: string
  /** Undefined also when events are missing. */
  takeover?: Takeover
  /** The tests that are going on, in the order in which they started. */
  runningTests: Pick<Extract<TestRunEvent, { type: 'test_started' }>, 'id' | 'title' | 'file'>[]
  /** The latest output. */
  log: TestRunLogLine[]
  isSavingArtifacts: boolean
}

export const noTestRunProgress: TestRunProgress = {
  runningTests: [],
  log: [],
  isSavingArtifacts: false,
}

/** Enough to follow a run. The Test Artifact run.log has the whole output. */
export const shownLogLines = 1000

export function applyTestRunEvent(progress: TestRunProgress, event: TestRunEvent): TestRunProgress {
  const { runningTests } = progress
  switch (event.type) {
    case 'waiting_for_runner':
      return { ...progress, waitingForRunnerSince: event.since }
    case 'run_started':
      return { ...progress, startedAt: event.startedAt }
    case 'tests_found': {
      const none = { passed: 0, failed: 0, skipped: 0, flaky: 0 }
      return { ...progress, counts: { ...none, ...progress.counts, total: event.total } }
    }
    case 'test_started': {
      const { id, title, file } = event
      // A retry starts the same test again.
      return { ...progress, runningTests: [...without(runningTests, id), { id, title, file }] }
    }
    case 'test_finished':
      return {
        ...progress,
        counts: event.counts,
        runningTests: without(runningTests, event.id),
      }
    case 'log':
      return { ...progress, log: withOutput(progress.log, event) }
    case 'preview':
      return { ...progress, preview: event.state }
    case 'takeover': {
      const { type: _, ...takeover } = event
      return { ...progress, takeover }
    }
    case 'artifacts_saving':
      return { ...progress, runningTests: [], isSavingArtifacts: true }
    case 'run_finished':
      return { ...progress, runningTests: [], isSavingArtifacts: false }
  }
}

/** Marks the place in the log where events got lost, and forgets what they may have changed. */
export function noteMissedEvents(progress: TestRunProgress): TestRunProgress {
  const text = 'Some output is missing here.'
  const log = withLines(progress.log, [{ text, source: 'gap' }])
  return { ...progress, takeover: undefined, log }
}

function without<Test extends { id: string }>(tests: readonly Test[], id: string): Test[] {
  return tests.filter((test) => test.id !== id)
}

function withOutput(
  log: TestRunLogLine[],
  { lines, skipped }: Extract<TestRunEvent, { type: 'log' }>,
): TestRunLogLine[] {
  const added = lines.map(({ text, stderr }) => ({
    text: plainText(text),
    source: stderr ? ('stderr' as const) : ('stdout' as const),
  }))
  if (skipped === 0) return withLines(log, added)
  const text = `${skipped} more lines are only in run.log, once the Test Run is over.`
  return withLines(log, [...added, { text, source: 'gap' }])
}

function withLines(
  log: TestRunLogLine[],
  lines: Omit<TestRunLogLine, 'number'>[],
): TestRunLogLine[] {
  const next = (log.at(-1)?.number ?? -1) + 1
  const added = lines.map((line, index) => ({ ...line, number: next + index }))
  return [...log, ...added].slice(-shownLogLines)
}
