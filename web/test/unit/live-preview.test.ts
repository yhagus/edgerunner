import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, unreachable } from '~/api/api-error'
import { laterPreviewState, openLivePreview } from '~/utils/live-preview'
import type { LivePreviewStatus } from '~/utils/live-preview'

/** Stands in for the browser's WebSocket. */
class FakeWebSocket extends EventTarget {
  static readonly CONNECTING = 0
  static opened: FakeWebSocket[] = []
  readyState = 0
  isClosedByPage = false

  constructor(readonly url: string) {
    super()
    FakeWebSocket.opened.push(this)
  }

  accept() {
    this.readyState = 1
    this.dispatchEvent(new Event('open'))
  }

  /** The API ends the connection, or with 1006 the network does. */
  end(code: number) {
    this.readyState = 3
    this.dispatchEvent(Object.assign(new Event('close'), { code }))
  }

  close() {
    this.isClosedByPage = true
  }
}

function open(createUrl = vi.fn(async () => `wss://qa.test/?link=${createUrl.mock.calls.length}`)) {
  const statuses: LivePreviewStatus[] = []
  const screens = { shown: 0, taken: 0 }
  const preview = openLivePreview({
    createUrl,
    showScreen(_socket, onShown) {
      screens.shown += 1
      onShown()
      return () => (screens.taken += 1)
    },
    onStatus: (status) => statuses.push(status),
  })
  return { createUrl, preview, screens, statuses }
}

function latestSocket(): FakeWebSocket {
  const socket = FakeWebSocket.opened.at(-1)
  if (!socket) throw new Error('no WebSocket was opened')
  return socket
}

function refusal(statusCode: number) {
  return new ApiError({ statusCode, errorCode: 'REFUSED', message: 'refused' })
}

const settle = () => vi.advanceTimersByTimeAsync(0)

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('WebSocket', FakeWebSocket)
  FakeWebSocket.opened = []
})
afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe('openLivePreview', () => {
  it.each([
    [1000, 'ended'],
    [1002, 'failed'],
    [1008, 'refused'],
    [1013, 'full'],
  ] as const)('takes the screen away and stays away after close code %i', async (code, status) => {
    const { createUrl, screens, statuses } = open()
    await settle()
    latestSocket().accept()
    latestSocket().end(code)
    await vi.advanceTimersByTimeAsync(60_000)

    expect(statuses).toEqual(['live', status])
    expect(screens).toEqual({ shown: 1, taken: 1 })
    expect(createUrl).toHaveBeenCalledTimes(1)
  })

  it.each([1001, 1006, 1011])('goes on with a new link after close code %i', async (code) => {
    const { screens, statuses } = open()
    await settle()
    latestSocket().accept()
    latestSocket().end(code)
    await vi.advanceTimersByTimeAsync(1_000)
    latestSocket().accept()

    expect(latestSocket().url).toBe('wss://qa.test/?link=2')
    expect(statuses).toEqual(['live', 'reconnecting', 'live'])
    expect(screens).toEqual({ shown: 2, taken: 1 })
  })

  it('waits longer after each failure in a row', async () => {
    const { createUrl } = open(
      vi.fn(async () => {
        throw unreachable()
      }),
    )
    await vi.advanceTimersByTimeAsync(2_999)
    expect(createUrl).toHaveBeenCalledTimes(2)
    await vi.advanceTimersByTimeAsync(1)
    expect(createUrl).toHaveBeenCalledTimes(3)
  })

  it.each([
    [403, 'refused'],
    [404, 'ended'],
    [400, 'failed'],
  ] as const)('gives up when a link is refused with %i', async (statusCode, status) => {
    const { createUrl, statuses } = open(
      vi.fn(async () => {
        throw refusal(statusCode)
      }),
    )
    await vi.advanceTimersByTimeAsync(60_000)

    expect(statuses).toEqual([status])
    expect(createUrl).toHaveBeenCalledTimes(1)
  })

  it('lets go of everything when it is closed', async () => {
    const { preview, screens, statuses } = open()
    await settle()
    latestSocket().accept()
    preview.close()
    latestSocket().end(1006)
    await vi.advanceTimersByTimeAsync(60_000)

    expect(latestSocket().isClosedByPage).toBe(true)
    expect(screens).toEqual({ shown: 1, taken: 1 })
    expect(statuses).toEqual(['live'])
    expect(FakeWebSocket.opened).toHaveLength(1)
  })

  // Browsers write the URL to the console when a page closes a WebSocket too early.
  it('closes a connection that is still opening only once it is open', async () => {
    const { preview, screens } = open()
    await settle()
    preview.close()
    expect(latestSocket().isClosedByPage).toBe(false)
    latestSocket().accept()

    expect(latestSocket().isClosedByPage).toBe(true)
    expect(screens.shown).toBe(0)
  })
})

describe('laterPreviewState', () => {
  it('never goes back', () => {
    expect(laterPreviewState('live', 'starting')).toBe('live')
    expect(laterPreviewState('starting', 'live')).toBe('live')
    expect(laterPreviewState('ended', undefined)).toBe('ended')
  })
})
