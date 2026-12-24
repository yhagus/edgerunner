import { isTemporary } from '~/api/api-error'

/**
 * `ended`: the final event arrived. `refused`: the API no longer lets this user
 * watch, or what they watched is gone.
 */
export type LiveStreamStatus = 'connecting' | 'open' | 'reconnecting' | 'ended' | 'refused'

export interface LiveStreamOptions {
  /** Creates a signed URL of the events. It is only valid for some minutes. */
  createUrl: () => Promise<string>
  /** The types to pass on, final ones included. `EventSource` drops all others. */
  eventTypes: readonly string[]
  /** The types after which nothing follows. A new connection would get 204. */
  finalEventTypes: readonly string[]
  onEvent: (type: string, data: unknown) => void
  /** Events are missing: load everything again, and apply the events that follow. */
  onReset: () => void
  onStatus: (status: LiveStreamStatus) => void
}

export interface LiveStream {
  close: () => void
}

const firstRetryMilliseconds = 1_000
const longestRetryMilliseconds = 30_000

/**
 * Follows live events of the API, see "Live events and leases" in the README of
 * the repository. The browser repairs a broken connection by itself. It gives
 * up when the answer is an error, for example because the signed URL expired;
 * then this goes on with a new URL after the last event that arrived.
 */
export function openLiveStream(options: LiveStreamOptions): LiveStream {
  let source: EventSource | undefined
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let lastEventId = ''
  let failuresInARow = 0
  let isClosed = false

  function close() {
    isClosed = true
    clearTimeout(retryTimer)
    source?.close()
  }

  function finish(status: 'ended' | 'refused') {
    close()
    options.onStatus(status)
  }

  async function connect() {
    let url: string
    try {
      url = await options.createUrl()
    } catch (error) {
      if (isClosed) return
      if (isTemporary(error)) retryLater()
      else finish('refused')
      return
    }
    if (!isClosed) listen(url)
  }

  function retryLater() {
    options.onStatus('reconnecting')
    // At once the first time, because most often only the URL has expired.
    const delay =
      failuresInARow === 0
        ? 0
        : Math.min(firstRetryMilliseconds * 2 ** (failuresInARow - 1), longestRetryMilliseconds)
    failuresInARow += 1
    retryTimer = setTimeout(() => void connect(), delay)
  }

  function listen(url: string) {
    const opened = new EventSource(withLastEventId(url, lastEventId))
    source = opened
    opened.addEventListener('open', () => {
      failuresInARow = 0
      options.onStatus('open')
    })
    opened.addEventListener('error', () => {
      if (isClosed) return
      if (opened.readyState === EventSource.CLOSED) retryLater()
      else options.onStatus('reconnecting')
    })
    opened.addEventListener('reset', () => {
      if (!isClosed) options.onReset()
    })
    for (const type of options.eventTypes) {
      opened.addEventListener(type, (event) => {
        if (isClosed) return
        lastEventId = event.lastEventId
        const data: unknown = JSON.parse(event.data)
        options.onEvent(type, data)
        if (options.finalEventTypes.includes(type)) finish('ended')
      })
    }
  }

  void connect()
  return { close }
}

function withLastEventId(url: string, lastEventId: string): string {
  if (!lastEventId) return url
  return `${url}${url.includes('?') ? '&' : '?'}${new URLSearchParams({ lastEventId })}`
}
