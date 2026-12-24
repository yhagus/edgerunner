import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, unreachable } from '~/api/api-error'
import { openLiveStream } from '~/utils/live-stream'
import type { LiveStreamStatus } from '~/utils/live-stream'

/** Stands in for the browser's EventSource, which Node does not have. */
class FakeEventSource extends EventTarget {
  static readonly CLOSED = 2
  static opened: FakeEventSource[] = []
  readyState = 0

  constructor(readonly url: string) {
    super()
    FakeEventSource.opened.push(this)
  }

  accept() {
    this.readyState = 1
    this.dispatchEvent(new Event('open'))
  }

  send(type: string, data: unknown, lastEventId = '') {
    this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(data), lastEventId }))
  }

  /** The connection broke. The browser connects again by itself. */
  interrupt() {
    this.readyState = 0
    this.dispatchEvent(new Event('error'))
  }

  /** The answer was not 200, such as 401 for an expired URL. */
  giveUp() {
    this.readyState = FakeEventSource.CLOSED
    this.dispatchEvent(new Event('error'))
  }

  close() {
    this.readyState = FakeEventSource.CLOSED
  }
}

function open(createUrl = vi.fn(async () => `/events?token=${createUrl.mock.calls.length}`)) {
  const events: unknown[] = []
  const statuses: LiveStreamStatus[] = []
  const stream = openLiveStream({
    createUrl,
    eventTypes: ['text', 'done'],
    finalEventTypes: ['done'],
    onEvent: (type, data) => events.push([type, data]),
    onReset: () => events.push('reset'),
    onStatus: (status) => statuses.push(status),
  })
  return { createUrl, events, statuses, stream }
}

function latestSource(): FakeEventSource {
  const source = FakeEventSource.opened.at(-1)
  if (!source) throw new Error('no EventSource was opened')
  return source
}

const settle = () => vi.advanceTimersByTimeAsync(0)

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('EventSource', FakeEventSource)
  FakeEventSource.opened = []
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('openLiveStream', () => {
  it('passes on events with their data', async () => {
    const { events, statuses } = open()
    await settle()
    latestSource().accept()
    latestSource().send('text', { n: 1 }, 'e-1')
    latestSource().send('reset', {})

    expect(events).toEqual([['text', { n: 1 }], 'reset'])
    expect(statuses).toEqual(['open'])
  })

  it('goes on after the last event with a fresh URL when the browser gives up', async () => {
    const { createUrl, statuses } = open()
    await settle()
    latestSource().accept()
    latestSource().send('text', { n: 1 }, 'e-1')
    latestSource().giveUp()
    await vi.advanceTimersByTimeAsync(60_000)

    expect(createUrl).toHaveBeenCalledTimes(2)
    expect(latestSource().url).toBe('/events?token=2&lastEventId=e-1')
    expect(statuses).toEqual(['open', 'reconnecting'])
  })

  it('leaves a broken connection to the browser', async () => {
    const { createUrl, statuses } = open()
    await settle()
    latestSource().accept()
    latestSource().interrupt()
    await vi.advanceTimersByTimeAsync(60_000)

    expect(createUrl).toHaveBeenCalledTimes(1)
    expect(statuses).toEqual(['open', 'reconnecting'])
  })

  it('connects again at once, and waits longer after each failure in a row', async () => {
    open()
    await settle()
    latestSource().giveUp()
    await settle()
    expect(FakeEventSource.opened).toHaveLength(2)

    latestSource().giveUp()
    await vi.advanceTimersByTimeAsync(1_000)
    expect(FakeEventSource.opened).toHaveLength(3)

    latestSource().giveUp()
    await vi.advanceTimersByTimeAsync(1_000)
    expect(FakeEventSource.opened).toHaveLength(3)
    await vi.advanceTimersByTimeAsync(1_000)
    expect(FakeEventSource.opened).toHaveLength(4)
  })

  it('stops after the final event', async () => {
    const { createUrl, events, statuses } = open()
    await settle()
    const source = latestSource()
    source.accept()
    source.send('done', {}, 'e-2')
    await vi.advanceTimersByTimeAsync(60_000)

    expect(events).toEqual([['done', {}]])
    expect(source.readyState).toBe(FakeEventSource.CLOSED)
    expect(createUrl).toHaveBeenCalledTimes(1)
    expect(statuses.at(-1)).toBe('ended')
  })

  it('tries again while the API is away', async () => {
    const createUrl = vi
      .fn<() => Promise<string>>()
      .mockRejectedValueOnce(unreachable())
      .mockResolvedValue('/events?token=2')
    open(createUrl)
    await vi.advanceTimersByTimeAsync(60_000)

    expect(FakeEventSource.opened).toHaveLength(1)
  })

  it('stops when the user may no longer watch', async () => {
    const forbidden = new ApiError({ statusCode: 403, errorCode: 'AUTH_FORBIDDEN', message: 'No' })
    const createUrl = vi.fn<() => Promise<string>>().mockRejectedValue(forbidden)
    const { statuses } = open(createUrl)
    await vi.advanceTimersByTimeAsync(60_000)

    expect(createUrl).toHaveBeenCalledTimes(1)
    expect(statuses).toEqual(['refused'])
  })

  it('opens nothing after it was closed', async () => {
    const { events, stream } = open()
    stream.close()
    await vi.advanceTimersByTimeAsync(60_000)
    expect(FakeEventSource.opened).toHaveLength(0)

    const second = open()
    await settle()
    second.stream.close()
    latestSource().send('text', { n: 1 }, 'e-1')
    await vi.advanceTimersByTimeAsync(60_000)

    expect(FakeEventSource.opened).toHaveLength(1)
    expect([...events, ...second.events]).toEqual([])
  })
})
