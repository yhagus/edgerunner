import { afterEach, describe, expect, it, vi } from 'vitest'
import { createAccessTokens } from '~/api/access-tokens'
import type { AccessTokens, IssuedToken } from '~/api/access-tokens'
import { ApiError, unreachable } from '~/api/api-error'

const hour = 3600

/** One browser: the tabs share the refresh cookie, storage, locks and channel. */
function openBrowser() {
  const channelName = crypto.randomUUID()
  const storage = memoryStorage()
  const tabs: AccessTokens[] = []
  const server = {
    cookie: 'refresh-0',
    valid: 'refresh-0',
    refreshes: 0,
    loginRevoked: false,
    lifetime: hour,
  }

  /** Rotates like the API: replaying a used refresh token revokes the login. */
  async function requestRefresh(): Promise<IssuedToken> {
    const presented = server.cookie
    await new Promise((resolve) => setTimeout(resolve, 5))
    if (presented !== server.valid) server.loginRevoked = true
    if (server.loginRevoked) {
      throw new ApiError({
        statusCode: 401,
        errorCode: 'AUTH_INVALID_REFRESH_TOKEN',
        message: 'Unauthorized',
      })
    }
    server.refreshes++
    server.valid = server.cookie = `refresh-${server.refreshes}`
    return { accessToken: `access-${server.refreshes}`, expiresIn: server.lifetime }
  }

  function openTab(
    options: { onLoginChanged?: () => void; requestRefresh?: () => Promise<IssuedToken> } = {},
  ) {
    const tab = createAccessTokens({
      requestRefresh: options.requestRefresh ?? requestRefresh,
      onLoginChanged: options.onLoginChanged ?? (() => {}),
      storage,
      channelName,
      settleMilliseconds: 50,
    })
    tabs.push(tab)
    return tab
  }

  return {
    server,
    storage,
    openTab,
    requestRefresh,
    close: () => tabs.forEach((tab) => tab.close()),
  }
}

function memoryStorage() {
  const values = new Map<string, string>()
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
    removeItem: (key: string) => void values.delete(key),
  }
}

let browser: ReturnType<typeof openBrowser>
afterEach(() => browser.close())

describe('access tokens', () => {
  it('refreshes once for requests that start together', async () => {
    browser = openBrowser()
    const tab = browser.openTab()

    const tokens = await Promise.all([tab.current(), tab.current(), tab.current()])

    expect(tokens).toEqual(['access-1', 'access-1', 'access-1'])
    expect(browser.server.refreshes).toBe(1)
  })

  it('shares one refresh between tabs that start together', async () => {
    browser = openBrowser()
    const [first, second] = [browser.openTab(), browser.openTab()]

    const tokens = await Promise.all([first.current(), second.current()])

    expect(tokens).toEqual(['access-1', 'access-1'])
    expect(browser.server).toMatchObject({ refreshes: 1, loginRevoked: false })
  })

  it('replaces a rejected token once, however many requests it failed', async () => {
    browser = openBrowser()
    const tab = browser.openTab()
    const rejected = await tab.current()

    const replacements = await Promise.all([tab.replace(rejected), tab.replace(rejected)])
    const late = await tab.replace(rejected)

    expect([...replacements, late]).toEqual(['access-2', 'access-2', 'access-2'])
  })

  it('renews a token before it expires', async () => {
    browser = openBrowser()
    browser.server.lifetime = 0
    const tab = browser.openTab()
    await tab.current()

    expect(await tab.current()).toBe('access-2')
  })

  it('waits for the refresh of a page that was closed before it answered', async () => {
    browser = openBrowser()
    const closedPage = browser.openTab({
      // The browser finishes the request and stores the cookie, but the page
      // is gone: nobody releases its marker.
      requestRefresh: () => {
        void browser.requestRefresh()
        return Promise.reject(unreachable('page closed'))
      },
    })
    await expect(closedPage.current()).rejects.toMatchObject({ status: 0 })

    const reloadedPage = browser.openTab()
    await reloadedPage.current()

    expect(browser.server.loginRevoked).toBe(false)
  })

  it('uses a token that was accepted at sign-in without refreshing', async () => {
    browser = openBrowser()
    const tab = browser.openTab()

    tab.accept({ accessToken: 'from-sign-in', expiresIn: hour })

    expect(await tab.current()).toBe('from-sign-in')
    expect(browser.server.refreshes).toBe(0)
  })

  it('tells the other tabs when the login changes', async () => {
    browser = openBrowser()
    const [ownChange, otherTabChange] = [vi.fn(), vi.fn()]
    const tab = browser.openTab({ onLoginChanged: ownChange })
    browser.openTab({ onLoginChanged: otherTabChange })

    tab.forget()

    await vi.waitFor(() => expect(otherTabChange).toHaveBeenCalledOnce())
    expect(ownChange).not.toHaveBeenCalled()
  })
})
