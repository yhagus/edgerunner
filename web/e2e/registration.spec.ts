import { newAccount } from './support/accounts'
import { expect, test } from './support/test'

test.use({ serverSettings: { SELF_REGISTRATION_ENABLED: 'true' } })

test('registers a read-only account when self-registration is on', async ({ page }) => {
  const account = newAccount('Rani Register')
  await page.goto('/login')
  await page.getByRole('link', { name: 'Create an account' }).click()
  await page.getByLabel('Name').fill(account.name)
  await page.getByLabel('Email').fill(account.email)
  await page.getByLabel('Password').fill(account.password)
  await page.getByRole('button', { name: 'Create account' }).click()

  await expect(page.getByRole('button', { name: `Account menu of ${account.name}` })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Users' })).toBeHidden()
})
