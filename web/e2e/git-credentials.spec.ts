import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { recordApiResponses } from './support/api-responses'
import { createGitCredential, newPrivateKey, unreachableGitHost } from './support/git-credentials'
import { createPrivateProject, createProject, createSyncedRepository } from './support/projects'
import { expect, test } from './support/test'

function credentialRow(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name })
}

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

async function openCreateForm(page: Page) {
  await page.getByRole('button', { name: 'Create Git Credential' }).click()
  return page.getByRole('dialog', { name: 'Create Git Credential' })
}

test('stores and replaces an access token without ever showing it', async ({ signIn, stack }) => {
  const name = `Bot ${randomUUID()}`
  const [token, newToken] = [`ghp-${randomUUID()}`, `ghp-${randomUUID()}`]
  const page = await signIn('qa_engineer', '/admin/git-credentials')
  const responses = recordApiResponses(page)
  const form = await openCreateForm(page)
  await form.getByLabel('Name', { exact: true }).fill(name)
  await form.getByLabel('Host').fill('https://git.example.com/')
  await form.getByRole('textbox', { name: 'Access token' }).fill(token)
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(form.getByText('Enter only the host, such as github.com')).toBeVisible()
  await form.getByLabel('Host').fill('git.example.com')
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(credentialRow(page, name)).toContainText('Access token for git.example.com')

  await chooseAction(page, name, 'Edit')
  const edit = page.getByRole('dialog', { name: `Edit ${name}` })
  await expect(edit.getByRole('textbox', { name: 'Access token' })).toHaveValue('')
  await expect(edit.getByLabel('User')).toHaveValue('git')
  await expect(edit.getByLabel('Host')).toHaveCount(0)
  await edit.getByRole('textbox', { name: 'Access token' }).fill(newToken)
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()

  const exposed = [...(await responses()), await page.content(), stack.controlPlane.logs()].join()
  expect(exposed).toContain(name)
  expect(exposed).not.toContain(token)
  expect(exposed).not.toContain(newToken)
})

test('stores an SSH key and refuses text that is none', async ({ signIn }) => {
  const name = `Key ${randomUUID()}`
  const page = await signIn('admin', '/admin/git-credentials')
  const form = await openCreateForm(page)
  await form.getByRole('radio', { name: 'SSH key' }).check()
  await expect(form.getByLabel('Host')).toHaveCount(0)
  await form.getByLabel('Name', { exact: true }).fill(name)
  await form.getByLabel('Private key').fill('ssh-ed25519 AAAA public@key')
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(form.getByText('Expected a private key in PEM format')).toBeVisible()

  await form.getByLabel('Private key').fill(newPrivateKey())
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(credentialRow(page, name)).toContainText('SSH key')
})

test('deletes a Git Credential only when no Tracked Repository uses it', async ({
  engineerApi,
  signIn,
}) => {
  const { name } = await createGitCredential(engineerApi)
  const { id: projectId } = await createPrivateProject(engineerApi)
  const page = await signIn('qa_engineer', `/projects/${projectId}/tracked-repositories`)
  await page.getByRole('button', { name: 'Register repository' }).click()
  const register = page.getByRole('dialog', { name: 'Register Remote Repository' })
  await register.getByLabel('Name').fill('Private')
  await register.getByLabel('Remote URL').fill(`https://${unreachableGitHost}/shop.git`)
  await register.getByLabel('Git Credential').click()
  await page.getByRole('option', { name }).click()
  await register.getByRole('button', { name: 'Register' }).click()
  await expect(page.getByRole('listitem', { name: 'Private' })).toContainText(name)

  await page.getByRole('link', { name: 'Git Credentials' }).click()
  await chooseAction(page, name, 'Delete')
  const confirmation = page.getByRole('dialog', { name: `Delete ${name}?` })
  await confirmation.getByRole('button', { name: 'Delete' }).click()
  await expect(confirmation.getByRole('alert')).toContainText('A Tracked Repository still uses it')
  await confirmation.getByRole('button', { name: 'Cancel' }).click()

  await page.goto(`/projects/${projectId}/tracked-repositories`)
  await chooseAction(page, 'Private', 'Delete')
  const removal = page.getByRole('dialog', { name: 'Delete Private?' })
  await removal.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('No remote repositories yet')).toBeVisible()

  await page.getByRole('link', { name: 'Git Credentials' }).click()
  await chooseAction(page, name, 'Delete')
  await confirmation.getByRole('button', { name: 'Delete' }).click()
  await expect(confirmation).toBeHidden()
  await expect(credentialRow(page, name)).toHaveCount(0)
})

test('is closed to viewers, who still see the repositories', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { id } = await createProject(adminApi)
  const remote = await newGitRemote()
  const { name } = await createSyncedRepository(adminApi, id, remote.url)
  const page = await signIn('viewer', `/projects/${id}/tracked-repositories`)

  await expect(page.getByRole('listitem', { name }).getByRole('status')).toHaveText('Synced')
  await expect(page.getByRole('button', { name: 'Register repository' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^(Sync|Actions for)/ })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Git Credentials' })).toHaveCount(0)

  await page.goto('/admin/git-credentials')
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})
