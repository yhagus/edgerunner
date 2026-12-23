import { ApiError } from './api-error'

// The API rotates the refresh cookie on every refresh and revokes the whole
// Login Session when a used one comes back. All tabs share that cookie, so
// only one refresh may be under way in the browser at any time:
//
// - Requests of one tab share a promise.
// - Tabs take turns with a Web Lock, and the tab that refreshed hands the new
//   access token to the others over a BroadcastChannel.
// - Reloading a page releases its lock while its refresh is still travelling.
//   A marker in storage survives the page, so that the next refresh waits for
//   the browser to receive the new cookie.
//
// Access tokens stay in memory: script injected later cannot read them from
// storage.

export interface IssuedToken {
  accessToken: string
  /** Lifetime in seconds. */
  expiresIn: number
}

export interface AccessTokens {
  /** Returns a usable token, refreshing first when there is none. */
  current: () => Promise<string>
  /** Returns another token than `rejected`, which the API refused. */
  replace: (rejected: string) => Promise<string>
  /** Starts using the token of a new sign-in. */
  accept: (issued: IssuedToken) => void
  /** Drops the token after signing out. */
  forget: () => void
  close: () => void
}

export interface AccessTokensOptions {
  /**
   * Calls the refresh endpoint. Must reject with an ApiError, whose status is
   * 0 when no answer arrived.
   */
  requestRefresh: () => Promise<IssuedToken>
  /** Runs when another tab signed in or out. */
  onLoginChanged: () => void
  storage: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>
  channelName: string
  /** How long an unanswered refresh may still deliver its cookie. */
  settleMilliseconds: number
}

interface HeldToken {
  value: string
  renewAt: number
}

type Message = { type: 'refreshed'; token: HeldToken } | { type: 'login-changed' }

/** Renewing at this share of the lifetime leaves time for slow requests. */
const usableShareOfLifetime = 0.9
const handOverMilliseconds = 20

export function createAccessTokens(options: AccessTokensOptions): AccessTokens {
  const lockName = `${options.channelName}:refresh`
  const pendingSinceKey = `${options.channelName}:refresh-pending-since`
  const channel = new BroadcastChannel(options.channelName)
  let held: HeldToken | undefined
  let refreshing: Promise<string> | undefined

  channel.addEventListener('message', (event: MessageEvent<Message>) => {
    if (event.data.type === 'refreshed') held = event.data.token
    else options.onLoginChanged()
  })

  function publish(message: Message) {
    channel.postMessage(message)
  }

  function hold(issued: IssuedToken): HeldToken {
    const usableMilliseconds = issued.expiresIn * 1000 * usableShareOfLifetime
    held = { value: issued.accessToken, renewAt: Date.now() + usableMilliseconds }
    return held
  }

  function usableToken(rejected?: string): string | undefined {
    if (!held || held.value === rejected || Date.now() >= held.renewAt) return undefined
    return held.value
  }

  function refresh(rejected?: string): Promise<string> {
    refreshing ??= refreshInTurn(rejected).finally(() => (refreshing = undefined))
    return refreshing
  }

  async function refreshInTurn(rejected?: string): Promise<string> {
    // Another tab may have refreshed while this one waited for its turn.
    return await navigator.locks.request(
      lockName,
      async () => usableToken(rejected) ?? (await rotate()),
    )
  }

  async function rotate(): Promise<string> {
    await settleUnansweredRefresh()
    options.storage.setItem(pendingSinceKey, String(Date.now()))
    try {
      const token = hold(await options.requestRefresh())
      options.storage.removeItem(pendingSinceKey)
      publish({ type: 'refreshed', token })
      // Keeps the lock until the waiting tabs have the token. One that gets
      // it later only refreshes once more.
      await delay(handOverMilliseconds)
      return token.value
    } catch (error) {
      const answered = error instanceof ApiError && error.status > 0
      if (answered) options.storage.removeItem(pendingSinceKey)
      throw error
    }
  }

  async function settleUnansweredRefresh() {
    const pendingSince = Number(options.storage.getItem(pendingSinceKey))
    const remaining = pendingSince + options.settleMilliseconds - Date.now()
    if (remaining <= 0) return
    // The limit guards against a clock that was set back.
    await delay(Math.min(remaining, options.settleMilliseconds))
  }

  return {
    current: async () => usableToken() ?? (await refresh()),
    replace: async (rejected) => usableToken(rejected) ?? (await refresh(rejected)),
    accept(issued) {
      hold(issued)
      publish({ type: 'login-changed' })
    },
    forget() {
      held = undefined
      publish({ type: 'login-changed' })
    },
    close: () => channel.close(),
  }
}

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, milliseconds))
}
