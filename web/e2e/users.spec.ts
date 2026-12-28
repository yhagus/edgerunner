import type { Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import { expect, test } from './support/test'

async function findUser(page: Page, email: string) {
  await page.getByRole('searchbox', { name: 'Search users' }).fill(email)
  const row = page.getByRole('row').filter({ hasText: email })
  await expect(row).toBeVisible()
  return row
}

test('creates an account that can sign in with its role', async ({ signIn }) => {
  const account = newAccount('Nadia New')
  const admin = await signIn('admin', '/admin/users')
  await admin.getByRole('button', { name: 'Create user' }).click()
  const form = admin.getByRole('dialog', { name: 'Create user' })
  await form.getByLabel('Name').fill(account.name)
  await form.getByLabel('Email').fill(account.email)
  await form.getByLabel('Password').fill(account.password)
  await form.getByRole('checkbox', { name: 'QA Engineer' }).check()
  await form.getByRole('button', { name: 'Create user' }).click()

  const row = await findUser(admin, account.email)
  await expect(row).toContainText('QA Engineer')
  await expect(row).toContainText('Active')
  const user = await signIn(account)
  await expect(user.getByRole('button', { name: `Account menu of ${account.name}` })).toBeVisible()
})

test('says which field is wrong and keeps the entered values', async ({ adminApi, signIn }) => {
  const existing = await createAccount(adminApi, newAccount('Eka Existing'), 'viewer')
  const admin = await signIn('admin', '/admin/users')
  await admin.getByRole('button', { name: 'Create user' }).click()
  const form = admin.getByRole('dialog', { name: 'Create user' })
  await form.getByLabel('Name').fill('Eka Duplicate')
  await form.getByLabel('Email').fill(existing.email)
  await form.getByLabel('Password').fill('short')
  await form.getByRole('button', { name: 'Create user' }).click()

  await expect(form.getByText('Use at least 8 characters')).toBeVisible()
  await expect(form.getByText('Choose at least one role')).toBeVisible()

  await form.getByLabel('Password').fill(existing.password)
  await form.getByRole('checkbox', { name: 'Viewer' }).check()
  await form.getByRole('button', { name: 'Create user' }).click()

  await expect(form.getByRole('alert')).toContainText('already uses this email')
  await expect(form.getByLabel('Name')).toHaveValue('Eka Duplicate')
})

test('changes the roles of an account', async ({ adminApi, signIn }) => {
  const account = await createAccount(adminApi, newAccount('Putra Promoted'), 'viewer')
  const admin = await signIn('admin', '/admin/users')
  const row = await findUser(admin, account.email)
  await row.getByRole('button', { name: 'Actions for Putra Promoted' }).click()
  await admin.getByRole('menuitem', { name: 'Edit' }).click()
  const form = admin.getByRole('dialog', { name: 'Edit Putra Promoted' })
  await form.getByRole('checkbox', { name: 'Viewer' }).uncheck()
  await form.getByRole('checkbox', { name: 'Admin' }).check()
  await form.getByRole('button', { name: 'Save' }).click()

  await expect(row).toContainText('Admin')
  await expect(row).not.toContainText('Viewer')
})

test('deactivates an account, which ends its login and refuses the next', async ({
  adminApi,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Lestari Leaving'), 'viewer')
  const user = await signIn(account, '/account/sessions')
  const admin = await signIn('admin', '/admin/users')
  const row = await findUser(admin, account.email)
  await row.getByRole('button', { name: 'Actions for Lestari Leaving' }).click()
  await admin.getByRole('menuitem', { name: 'Deactivate' }).click()
  await admin
    .getByRole('dialog', { name: 'Deactivate Lestari Leaving?' })
    .getByRole('button', { name: 'Deactivate' })
    .click()
  await expect(row).toContainText('Deactivated')

  await user.reload()
  await expect(user).toHaveURL(/\/login/)
  await user.getByLabel('Email').fill(account.email)
  await user.getByLabel('Password').fill(account.password)
  await user.getByRole('button', { name: 'Sign in' }).click()
  await expect(user.getByRole('alert')).toContainText('This account is deactivated')
})

test('says when a search finds nobody', async ({ signIn }) => {
  const page = await signIn('admin', '/admin/users?search=nobody-has-this-name')

  await expect(page.getByText('No user matches “nobody-has-this-name”')).toBeVisible()
  await page.getByRole('button', { name: 'Clear search' }).click()
  // Accounts of other tests can push any given one off the first page.
  await expect(page.getByRole('button', { name: /^Actions for / }).first()).toBeVisible()
})

test('keeps letters that are typed while the search goes into the address', async ({ signIn }) => {
  const page = await signIn('admin', '/admin/users')
  const search = page.getByRole('searchbox', { name: 'Search users' })
  await expect(page.getByRole('button', { name: /^Actions for / }).first()).toBeVisible()
  // The next letter comes right after the address changed, which no real typing hits reliably.
  await search.evaluate((field) => {
    if (!(field instanceof HTMLInputElement)) return
    const replaceState = history.replaceState.bind(history)
    history.replaceState = (...change) => {
      history.replaceState = replaceState
      replaceState(...change)
      field.value += 'er'
      field.dispatchEvent(new Event('input', { bubbles: true }))
    }
  })
  await search.fill('view')

  await expect(page).toHaveURL(/search=viewer$/)
  await expect(search).toHaveValue('viewer')
})
