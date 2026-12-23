import type { Page } from '@playwright/test'
import { expect, test } from './support/test'

// Access tokens expire while the tests run, so the dashboard has to refresh.
const accessTokenSeconds = 2
test.use({ serverSettings: { ACCESS_TOKEN_TTL: `${accessTokenSeconds}s` } })

const loginSessions = (page: Page) => page.getByRole('table', { name: 'Your Login Sessions' })

async function outliveAccessToken(page: Page) {
  // The one wait that nothing on the page announces: a token expiring.
  await page.waitForTimeout(accessTokenSeconds * 1000 + 200)
}

test('stays signed in after the access token expires', async ({ signIn }) => {
  const page = await signIn('viewer', '/account/sessions')
  await expect(loginSessions(page)).toContainText('This device')
  await outliveAccessToken(page)

  await page.getByRole('link', { name: 'Login Sessions' }).click()
  await page.reload()

  await expect(loginSessions(page)).toContainText('This device')
})

test('keeps all tabs signed in while they refresh together', async ({ signIn }) => {
  const firstTab = await signIn('viewer', '/account/sessions')
  const tabs = [firstTab, await firstTab.context().newPage(), await firstTab.context().newPage()]
  for (let round = 0; round < 2; round++) {
    await Promise.all(tabs.map((tab) => tab.goto('/account/sessions')))
    await Promise.all(tabs.map((tab) => expect(loginSessions(tab)).toContainText('This device')))
    await outliveAccessToken(firstTab)
  }
})

test('stays signed in when a page reloads during its refresh', async ({ signIn, stack }) => {
  const page = await signIn('viewer', '/account/sessions')
  const refreshPath = '/api/v1/auth/refresh'
  // The server has already replaced the cookie when the reload interrupts.
  stack.dashboard.delayAnswers(refreshPath, 500)
  const refreshSent = page.waitForRequest(`**${refreshPath}`)
  await page.reload()
  await refreshSent
  await page.reload()

  await expect(loginSessions(page)).toContainText('This device')
  stack.dashboard.delayAnswers(refreshPath, 0)
})
