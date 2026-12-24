import type { Page } from '@playwright/test'

/**
 * Keeps the requests of a method to a path waiting, to see what the page does
 * meanwhile. `fail` answers them with an error, and `pass` lets the server answer.
 */
export async function holdRequests(page: Page, method: string, path: RegExp) {
  const { promise: outcome, resolve: decide } = Promise.withResolvers<'fail' | 'pass'>()
  await page.route(path, async (route) => {
    if (route.request().method() !== method) return route.fallback()
    if ((await outcome) === 'pass') return route.fallback()
    await route.fulfill({
      status: 503,
      json: { statusCode: 503, errorCode: 'SERVICE_UNAVAILABLE', message: 'e2e' },
    })
  })
  return { fail: () => decide('fail'), pass: () => decide('pass') }
}
