import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import { expect, test } from './support/test'

interface AuthProfileValues {
  name: string
  host: string
  token: string
}

/** Values that no other test uses. */
function newAuthProfile(name: string): AuthProfileValues {
  const id = randomUUID().slice(0, 8)
  return { name: `${name} ${id}`, host: `${id}.example.com`, token: `sk-e2e-${randomUUID()}` }
}

function authProfileRow(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name })
}

async function createAuthProfile(page: Page, { name, host, token }: AuthProfileValues) {
  await page.getByRole('button', { name: 'Create Auth Profile' }).click()
  const form = page.getByRole('dialog', { name: /^Create/ })
  await form.getByLabel('Name').fill(name)
  await form.getByLabel('Base URL').fill(`https://${host}/`)
  await form.getByLabel('Auth token').fill(token)
  await form.getByLabel('Allowed models').fill('claude-sonnet')
  await form.getByLabel('Allowed models').press('Enter')
  await form.getByLabel('Allowed models').fill('claude-haiku')
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(authProfileRow(page, name)).toBeVisible()
}

async function openEditForm(page: Page, name: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: 'Edit' }).click()
}

/** Returns a function that reads the bodies of all API responses since. */
function recordApiResponses(page: Page): () => Promise<string[]> {
  const bodies: Promise<string>[] = []
  page.on('response', (response) => {
    // A reload can discard a body before it is read.
    if (response.url().includes('/api/')) bodies.push(response.text().catch(() => ''))
  })
  return () => Promise.all(bodies)
}

test('shares an Auth Profile that engineers can read and viewers cannot', async ({ signIn }) => {
  const teamProfile = newAuthProfile('Team gateway')
  const { name, host } = teamProfile
  const admin = await signIn('admin', '/admin/auth-profiles')
  await createAuthProfile(admin, teamProfile)

  const row = authProfileRow(admin, name)
  await expect(row).toContainText(`https://${host}`)
  await expect(row).toContainText('claude-haiku')
  await expect(row).toContainText('claude-sonnet (default)')

  const engineer = await signIn('qa_engineer')
  await engineer.getByRole('link', { name: 'Shared Auth Profiles' }).click()
  await expect(authProfileRow(engineer, name)).toBeVisible()
  await expect(engineer.getByRole('button', { name: 'Create Auth Profile' })).toBeHidden()
  await expect(engineer.getByRole('button', { name: /^Actions for/ })).toHaveCount(0)

  const viewer = await signIn('viewer', '/admin/auth-profiles')
  await expect(viewer.getByText('You do not have access to this page')).toBeVisible()
  await expect(viewer.getByRole('link', { name: /Auth Profiles/ })).toHaveCount(0)
})

test('keeps, protects and replaces the saved token without ever showing it', async ({
  signIn,
  stack,
}) => {
  const authProfile = newAuthProfile('Rotated')
  const { name, host, token } = authProfile
  const newToken = `sk-e2e-${randomUUID()}`
  // The audit trail names the values that each update carried.
  const updates = () =>
    stack.controlPlane
      .logs()
      .split('\n')
      .filter((line) => line.includes('action=auth_profile.update') && line.includes(host))
  const page = await signIn('qa_engineer', '/account/auth-profiles')
  const responses = recordApiResponses(page)
  await createAuthProfile(page, authProfile)
  const form = page.getByRole('dialog', { name: `Edit ${name}` })

  await openEditForm(page, name)
  await expect(form.getByText('A token is saved')).toBeVisible()
  await expect(form.getByLabel('Auth token')).toHaveValue('')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toBeHidden()
  await expect.poll(updates).toEqual([expect.not.stringContaining('auth_token')])

  await openEditForm(page, name)
  await expect(form.getByText('requires the auth token again')).toBeVisible()
  await form.getByLabel('Base URL').fill(`https://new.${host}`)
  await expect(form.getByText('The saved token is never sent to a new base URL')).toBeVisible()
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByText('Enter the auth token', { exact: true })).toBeVisible()
  await form.getByLabel('Auth token').fill(newToken)
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(authProfileRow(page, name)).toContainText(`https://new.${host}`)
  await expect
    .poll(updates)
    .toEqual([
      expect.not.stringContaining('auth_token'),
      expect.stringMatching(/outcome=success.*auth_token/),
    ])

  await page.reload()
  await expect(authProfileRow(page, name)).toBeVisible()
  const exposed = [...(await responses()), await page.content(), stack.controlPlane.logs()].join()
  expect(exposed).toContain(host)
  expect(exposed).not.toContain(token)
  expect(exposed).not.toContain(newToken)
})

test('hides a personal Auth Profile from everyone else', async ({ adminApi, signIn }) => {
  const authProfile = newAuthProfile('Private')
  const owner = await signIn('qa_engineer', '/account/auth-profiles')
  await createAuthProfile(owner, authProfile)
  const colleagueAccount = await createAccount(adminApi, newAccount('Citra'), 'qa_engineer')

  const colleague = await signIn(colleagueAccount, '/account/auth-profiles')
  await expect(colleague.getByText('You have no personal Auth Profiles yet')).toBeVisible()

  const admin = await signIn('admin', '/account/auth-profiles')
  await expect(admin.getByText('You have no personal Auth Profiles yet')).toBeVisible()
  const sharedList = admin.waitForResponse('**/api/v1/auth-profiles/shared')
  await admin.getByRole('link', { name: 'Shared Auth Profiles' }).click()
  expect(await (await sharedList).text()).not.toContain(authProfile.name)
})

test('deletes an Auth Profile after asking', async ({ signIn }) => {
  const authProfile = newAuthProfile('Obsolete')
  const page = await signIn('qa_engineer', '/account/auth-profiles')
  await createAuthProfile(page, authProfile)

  await page.getByRole('button', { name: `Actions for ${authProfile.name}` }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page
    .getByRole('dialog', { name: `Delete ${authProfile.name}?` })
    .getByRole('button', { name: 'Delete' })
    .click()

  await expect(authProfileRow(page, authProfile.name)).toHaveCount(0)
  await page.reload()
  await expect(page.getByRole('row', { name: 'Name' })).toBeVisible()
  await expect(page.getByText('Loading Auth Profiles')).toBeHidden()
  await expect(authProfileRow(page, authProfile.name)).toHaveCount(0)
})

test('offers only the allowed models as the default', async ({ signIn }) => {
  const page = await signIn('qa_engineer', '/account/auth-profiles')
  await page.getByRole('button', { name: 'Create Auth Profile' }).click()
  const form = page.getByRole('dialog', { name: 'Create personal Auth Profile' })
  const allowedModels = form.getByLabel('Allowed models')
  const defaultModel = form.getByLabel('Default model')
  await expect(defaultModel).toBeDisabled()

  await allowedModels.fill('claude-opus')
  await allowedModels.press('Enter')
  await expect(defaultModel).toHaveText('claude-opus')
  await allowedModels.evaluate((field) => {
    const clipboardData = new DataTransfer()
    clipboardData.setData('text', 'claude-sonnet, claude-haiku\n')
    field.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true }))
  })
  await expect(defaultModel).toHaveText('claude-opus')

  await form.getByRole('button', { name: 'claude-opus' }).click()
  await expect(defaultModel).toHaveText('Choose a model')
  await defaultModel.click()
  await expect(page.getByRole('option')).toHaveText(['claude-sonnet', 'claude-haiku'])
  await page.getByRole('option', { name: 'claude-haiku' }).click()
  await expect(defaultModel).toHaveText('claude-haiku')
})

test('explains what the server refuses and keeps the entered values', async ({ signIn }) => {
  const authProfile = newAuthProfile('Taken')
  const page = await signIn('qa_engineer', '/account/auth-profiles')
  await createAuthProfile(page, authProfile)
  await page.getByRole('button', { name: 'Create Auth Profile' }).click()
  const form = page.getByRole('dialog', { name: 'Create personal Auth Profile' })
  await form.getByLabel('Name').fill(authProfile.name)
  await form.getByLabel('Base URL').fill('http://gateway.example.com')
  await form.getByLabel('Auth token').fill(authProfile.token)
  await form.getByLabel('Allowed models').fill('claude-sonnet')
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(form.getByText('Must be an https URL')).toBeVisible()

  await form.getByLabel('Base URL').fill(`https://${authProfile.host}`)
  await form.getByRole('button', { name: 'Create' }).click()

  await expect(form.getByRole('alert')).toContainText('already have an Auth Profile with this name')
  await expect(form.getByLabel('Name')).toHaveValue(authProfile.name)
})
