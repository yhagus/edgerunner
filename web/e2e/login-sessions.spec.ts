import type { Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import { expect, test } from './support/test'

const devices = (page: Page) => page.getByRole('cell', { name: /^Chrome on/ })

test('signs out everywhere in the browser', async ({ signIn }) => {
  const page = await signIn('viewer', '/account/sessions')
  const otherTab = await page.context().newPage()
  await otherTab.goto('/account/sessions')
  await expect(otherTab.getByRole('table')).toContainText('This device')

  await page.getByRole('button', { name: /^Account menu/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()

  await expect(page).toHaveURL('/login')
  await expect(otherTab).toHaveURL(/\/login/)
  await page.goto('/account/sessions')
  await expect(page).toHaveURL(/\/login/)
})

test('signs out a chosen device', async ({ adminApi, signIn }) => {
  const account = await createAccount(adminApi, newAccount('Dian Devices'), 'viewer')
  const lostDevice = await signIn(account, '/account/sessions')
  const page = await signIn(account, '/account/sessions')
  await lostDevice.reload()
  await expect(devices(lostDevice)).toHaveCount(2)

  await page.getByRole('button', { name: /^Sign out Chrome/ }).click()

  await expect(devices(page)).toHaveCount(1)
  await lostDevice.getByRole('button', { name: 'Sign out other devices' }).click()
  await lostDevice.getByRole('button', { name: 'Sign out devices' }).click()
  await expect(lostDevice).toHaveURL(/\/login\?ended=true/)
  await expect(lostDevice.getByText('Your Login Session has ended')).toBeVisible()
})

test('signs out all other devices after confirmation', async ({ adminApi, signIn }) => {
  const account = await createAccount(adminApi, newAccount('Oki Others'), 'viewer')
  await signIn(account)
  await signIn(account)
  const page = await signIn(account, '/account/sessions')
  await expect(devices(page)).toHaveCount(3)

  await page.getByRole('button', { name: 'Sign out other devices' }).click()
  await page.getByRole('button', { name: 'Sign out devices' }).click()

  await expect(devices(page)).toHaveCount(1)
  await expect(page.getByRole('table')).toContainText('This device')
})

test('explains a failed request and loads after another try', async ({ signIn }) => {
  const page = await signIn('viewer', '/login')
  await page.route('**/api/v1/auth/sessions', (route) => route.abort())
  await page.goto('/account/sessions')
  await expect(page.getByRole('alert')).toContainText('The server cannot be reached')

  await page.unroute('**/api/v1/auth/sessions')
  await page.getByRole('button', { name: 'Try again' }).click()

  await expect(page.getByRole('table')).toContainText('This device')
})
