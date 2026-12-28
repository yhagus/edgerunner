import type { Page } from '@playwright/test'
import { createPrivateProject, createProject, createSyncedRepository } from './support/projects'
import { createSecret, createTargetEnvironment, mapBranch } from './support/target-environments'
import { expect, test } from './support/test'

function environmentItem(page: Page, name: string) {
  return page.getByRole('listitem', { name })
}

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

test('creates Target Environments and moves the default to the newest', async ({
  engineerApi,
  signIn,
}) => {
  const { id } = await createPrivateProject(engineerApi)
  await createTargetEnvironment(engineerApi, id, { name: 'dev', isDefault: true })
  const page = await signIn('qa_engineer', `/projects/${id}`)
  await page
    .getByRole('navigation', { name: 'Project' })
    .getByRole('link', { name: 'Target Environments' })
    .click()
  await expect(environmentItem(page, 'dev')).toContainText('Default')

  await page.getByRole('button', { name: 'Create Target Environment' }).click()
  const form = page.getByRole('dialog', { name: 'Create Target Environment' })
  await form.getByLabel('Name').fill('stg')
  await form.getByLabel('Web base URL').fill('stg.acme.test')
  await form.getByLabel('API base URL').fill('http://127.0.0.1:8000')
  await form.getByRole('switch', { name: 'Default' }).click()
  await form.getByRole('button', { name: 'Create' }).click()
  await expect(form.getByText('Start with https:// or http://')).toBeVisible()
  await form.getByLabel('Web base URL').fill('https://stg.acme.test/shop')
  await form.getByRole('button', { name: 'Create' }).click()
  // The API decides which addresses a test may call.
  await expect(form.getByText('Loopback and link-local addresses are not reachable')).toBeVisible()
  await form.getByLabel('API base URL').fill('https://api.stg.acme.test')
  await form.getByRole('button', { name: 'Create' }).click()

  const stg = environmentItem(page, 'stg')
  await expect(stg).toContainText('https://stg.acme.test/shop')
  await expect(stg).toContainText('https://api.stg.acme.test')
  await expect(stg).toContainText('Default')
  await expect(environmentItem(page, 'dev')).not.toContainText('Default')
})

test('changes and deletes a Target Environment', async ({ engineerApi, signIn }) => {
  const { id } = await createPrivateProject(engineerApi)
  await createTargetEnvironment(engineerApi, id, { name: 'dev' })
  await createTargetEnvironment(engineerApi, id, { name: 'stg' })
  const page = await signIn('qa_engineer', `/projects/${id}/environments`)

  await environmentItem(page, 'dev').getByRole('link', { name: 'dev', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'dev', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Edit' }).click()
  const form = page.getByRole('dialog', { name: 'Edit dev' })
  await expect(form.getByLabel('Web base URL')).toHaveValue('https://dev.acme.test')
  await form.getByLabel('Name').fill('stg')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form.getByRole('alert')).toContainText('Another Target Environment')
  await form.getByLabel('Name').fill('preview')
  await form.getByLabel('Web base URL').fill('https://preview.acme.test')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('heading', { name: 'preview' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'https://preview.acme.test' })).toBeVisible()

  await page.getByRole('link', { name: 'All Target Environments' }).click()
  await chooseAction(page, 'preview', 'Delete')
  const confirmation = page.getByRole('dialog', { name: 'Delete preview?' })
  await expect(confirmation).toContainText('Environment Secrets')
  await confirmation.getByRole('button', { name: 'Delete' }).click()
  await expect(environmentItem(page, 'preview')).toHaveCount(0)
  await expect(environmentItem(page, 'stg')).toBeVisible()
})

test('shows a viewer everything but secret values, without any way to change it', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const { id } = await createProject(adminApi)
  const remote = await newGitRemote()
  const repository = await createSyncedRepository(adminApi, id, remote.url)
  const stg = await createTargetEnvironment(adminApi, id, { name: 'stg' })
  await mapBranch(adminApi, stg, repository.id, 'staging')
  await createSecret(adminApi, stg, 'QA_PASSWORD')
  const page = await signIn('viewer', `/projects/${id}/environments`)
  await expect(environmentItem(page, 'stg')).toBeVisible()
  await expect(page.getByRole('main').getByRole('button')).toHaveCount(0)

  await environmentItem(page, 'stg').getByRole('link', { name: 'stg', exact: true }).click()
  await expect(page.getByRole('listitem', { name: repository.name })).toContainText('staging')
  await expect(page.getByRole('row').filter({ hasText: 'QA_PASSWORD' })).toBeVisible()
  await expect(page.getByRole('main').getByRole('button')).toHaveCount(0)
})
