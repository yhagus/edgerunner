import { apiErrorOf, isTemporary } from '~/api/api-error'

/** How far the browser of a Test Run is that people can watch, in this order. */
const previewStates = ['none', 'starting', 'live', 'ended']

/** Of two reports about a browser, returns the one that is further. */
export function laterPreviewState(state: string, other: string | undefined): string {
  if (other === undefined) return state
  return previewStates.indexOf(other) > previewStates.indexOf(state) ? other : state
}

/**
 * `ended`: the browser is gone. `full`: too many people are watching.
 * `refused`: this user may not watch any more.
 */
export type LivePreviewStatus =
  | 'connecting'
  | 'live'
  | 'reconnecting'
  | 'ended'
  | 'full'
  | 'refused'
  | 'failed'

type FinalStatus = Extract<LivePreviewStatus, 'ended' | 'full' | 'refused' | 'failed'>

export interface LivePreviewOptions {
  /** Creates a signed URL of the preview. It is only valid for some minutes. */
  createUrl: () => Promise<string>
  /**
   * Shows the screen that arrives through a socket that has just opened, and
   * returns a function that takes it away. Nothing is sent twice, so it has to
   * listen before it returns.
   */
  showScreen: (socket: WebSocket, onShown: () => void) => () => void
  onStatus: (status: LivePreviewStatus) => void
}

export interface LivePreview {
  close: () => void
}

const firstRetryMilliseconds = 1_000
const longestRetryMilliseconds = 30_000

/**
 * The close codes after which a new connection would not help, see "Live
 * preview" in the README of the repository.
 */
const finalCloseCodes: Record<number, FinalStatus> = {
  1000: 'ended',
  1002: 'failed',
  1008: 'refused',
  1013: 'full',
}

/** Connects to the live preview of a browser until it ends, each time with a new signed URL. */
export function openLivePreview(options: LivePreviewOptions): LivePreview {
  let socket: WebSocket | undefined
  let takeScreenAway: (() => void) | undefined
  let retryTimer: ReturnType<typeof setTimeout> | undefined
  let failuresInARow = 0
  let isClosed = false

  function close() {
    isClosed = true
    clearTimeout(retryTimer)
    dropScreen()
    // Browsers write the signed URL to the console when a connection is closed
    // before it is open, so `listen` closes that one later.
    if (socket?.readyState !== WebSocket.CONNECTING) socket?.close()
  }

  function dropScreen() {
    takeScreenAway?.()
    takeScreenAway = undefined
  }

  function finish(status: FinalStatus) {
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
      else finish(statusOfRefusal(error))
      return
    }
    if (!isClosed) listen(url)
  }

  function retryLater() {
    options.onStatus('reconnecting')
    const delay = Math.min(firstRetryMilliseconds * 2 ** failuresInARow, longestRetryMilliseconds)
    failuresInARow += 1
    retryTimer = setTimeout(() => void connect(), delay)
  }

  function listen(url: string) {
    const opened = new WebSocket(url)
    socket = opened
    opened.addEventListener('open', () => {
      if (isClosed) opened.close()
      else takeScreenAway = options.showScreen(opened, handleShown)
    })
    opened.addEventListener('close', ({ code }) => {
      if (isClosed) return
      dropScreen()
      const status = finalCloseCodes[code]
      if (status) finish(status)
      else retryLater()
    })
  }

  function handleShown() {
    failuresInARow = 0
    options.onStatus('live')
  }

  void connect()
  return { close }
}

function statusOfRefusal(error: unknown): FinalStatus {
  switch (apiErrorOf(error)?.status) {
    case 401:
    case 403:
      return 'refused'
    case 404:
      return 'ended'
    default:
      return 'failed'
  }
}

/** Turns the URL of a signed link, which can be relative to `origin`, into that of a WebSocket. */
export function webSocketUrl(link: string, origin: string): string {
  const url = new URL(link, origin)
  url.protocol = url.protocol === 'https:' ? 'wss:' : 'ws:'
  return url.href
}
