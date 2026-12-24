import { describe, expect, it } from 'vitest'
import {
  applyTestRunEvent,
  noTestRunProgress,
  noteMissedEvents,
  shownLogLines,
  testRunEventOf,
} from '~/utils/test-run-event'
import type { TestRunEvent } from '~/utils/test-run-event'

const cart = { id: 'a', title: 'adds an item', file: 'tests/browser/cart.spec.ts', line: 3 }
const login = { id: 'b', title: 'signs in', file: 'tests/browser/login.spec.ts', line: 5 }
const counts = { total: 2, passed: 0, failed: 0, skipped: 0, flaky: 0 }

function after(...events: TestRunEvent[]) {
  return events.reduce(applyTestRunEvent, noTestRunProgress)
}

describe('progress of a Test Run', () => {
  it('lists the tests that are going on', () => {
    const progress = after(
      { type: 'tests_found', total: 2 },
      { type: 'test_started', ...cart },
      { type: 'test_started', ...login },
      { type: 'test_finished', id: 'a', counts: { ...counts, passed: 1 } },
    )

    expect(progress.runningTests.map(({ title }) => title)).toEqual(['signs in'])
    expect(progress.counts).toEqual({ ...counts, passed: 1 })
  })

  it('knows since when the run waits for a runner', () => {
    const event = testRunEventOf('waiting_for_runner', { since: '2026-12-24T10:00:00Z' })
    if (!event) throw new Error('not an event')

    expect(after(event).waitingForRunnerSince).toBe('2026-12-24T10:00:00Z')
  })

  it('knows that people can watch the browser', () => {
    const event = testRunEventOf('preview', { state: 'live' })
    if (!event) throw new Error('not an event')

    expect(after({ type: 'preview', state: 'starting' }, event).preview).toBe('live')
  })

  it('lists a test once while it is tried again', () => {
    const progress = after({ type: 'test_started', ...cart }, { type: 'test_started', ...cart })

    expect(progress.runningTests).toHaveLength(1)
  })

  it('keeps the latest output without colours and names what is missing', () => {
    const line = { text: '\u001b[32mok\u001b[0m', stderr: false }
    const progress = noteMissedEvents(
      after({ type: 'log', lines: Array.from({ length: shownLogLines }, () => line), skipped: 7 }),
    )

    expect(progress.log).toHaveLength(shownLogLines)
    expect(progress.log[0]).toEqual({ number: 2, text: 'ok', source: 'stdout' })
    expect(progress.log.slice(-2).map(({ text }) => text)).toEqual([
      '7 more lines are only in run.log, once the Test Run is over.',
      'Some output is missing here.',
    ])
  })

  it('ignores events that it does not know', () => {
    expect(testRunEventOf('test_paused', { id: 'a' })).toBeUndefined()
    expect(testRunEventOf('tests_found', { total: 'many' })).toBeUndefined()
  })
})
