import { roleAccounts } from './support/accounts'
import { expect, test } from './support/test'

const { viewer } = roleAccounts

test('signs in and returns to the requested page', async ({ page }) => {
  await page.goto('/account/sessions?from=link')
  await page.getByLabel('Email').fill(viewer.email)
  await page.getByLabel('Password').fill(viewer.password)
  await page.getByRole('button', { name: 'Sign in' }).click()

  await expect(page).toHaveURL('/account/sessions?from=link')
  await expect(page.getByRole('heading', { name: 'Login Sessions' })).toBeVisible()
})

test('explains a wrong password and keeps the visitor signed out', async ({ page }) => {
  await page.goto('/login')
  await page.getByLabel('Email').fill(viewer.email)
  await page.getByLabel('Password').fill('not-the-password')
  await page.getByRole('button', { name: 'Sign in' }).click()

  await expect(page.getByRole('alert')).toContainText('do not match an account')
  await page.goto('/')
  await expect(page).toHaveURL(/\/login/)
})

test('hides registration while self-registration is off', async ({ page }) => {
  const settingsLoaded = page.waitForResponse('**/api/v1/auth/settings')
  await page.goto('/login')
  await settingsLoaded
  await expect(page.getByRole('button', { name: 'Sign in' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Create an account' })).toBeHidden()

  await page.goto('/register')
  await expect(page.getByText('Self-registration is turned off')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Create account' })).toBeHidden()
})
