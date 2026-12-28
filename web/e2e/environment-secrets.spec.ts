import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { recordApiResponses } from './support/api-responses'
import { createPrivateProject } from './support/projects'
import { createSecret, createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

function secretRow(page: Page, key: string) {
  return page.getByRole('row').filter({ hasText: key })
}

async function openCreateForm(page: Page) {
  await page.getByRole('button', { name: 'Add Environment Secret' }).click()
  return page.getByRole('dialog', { name: 'Add Environment Secret' })
}

test('stores and rotates a secret without ever showing its value', async ({
  engineerApi,
  signIn,
  stack,
}) => {
  const [value, newValue] = [`first-${randomUUID()}`, `second-${randomUUID()}`]
  const { id } = await createPrivateProject(engineerApi)
  const stg = await createTargetEnvironment(engineerApi, id)
  const page = await signIn('qa_engineer', `/projects/${id}/environments/${stg.id}`)
  const responses = recordApiResponses(page)

  const form = await openCreateForm(page)
  await form.getByLabel('Key name').fill('QA_PASSWORD')
  await form.getByRole('textbox', { name: 'Value' }).fill(value)
  await form.getByRole('button', { name: 'Add' }).click()
  await expect(form).toBeHidden()
  await expect(secretRow(page, 'QA_PASSWORD')).toBeVisible()

  await page.getByRole('button', { name: 'Rotate QA_PASSWORD' }).click()
  const rotation = page.getByRole('dialog', { name: 'Rotate QA_PASSWORD' })
  await expect(rotation).toContainText('cannot be shown')
  await expect(rotation.getByRole('textbox', { name: 'Value' })).toHaveValue('')
  await rotation.getByRole('textbox', { name: 'Value' }).fill(newValue)
  await rotation.getByRole('button', { name: 'Rotate' }).click()
  await expect(rotation).toBeHidden()
  const path = `/api/v1/projects/${id}/target-environments/${stg.id}/secrets/QA_PASSWORD`
  expect(stack.dashboard.sentBodies('PATCH', path)).toEqual([JSON.stringify({ value: newValue })])

  await page.reload()
  await expect(secretRow(page, 'QA_PASSWORD')).toBeVisible()
  const exposed = [...(await responses()), await page.content(), stack.controlPlane.logs()].join()
  expect(exposed).toContain('QA_PASSWORD')
  expect(exposed).not.toContain(value)
  expect(exposed).not.toContain(newValue)
})

test('explains which key names cannot be used', async ({ engineerApi, signIn }) => {
  const { id } = await createPrivateProject(engineerApi)
  const stg = await createTargetEnvironment(engineerApi, id)
  await createSecret(engineerApi, stg, 'QA_USER')
  const page = await signIn('qa_engineer', `/projects/${id}/environments/${stg.id}`)
  const form = await openCreateForm(page)

  await form.getByRole('button', { name: 'Names that are not allowed' }).click()
  await expect(form.getByText('PLAYWRIGHT_', { exact: true })).toBeVisible()
  await form.getByLabel('Key name').fill('NODE_OPTIONS')
  await form.getByLabel('Key name').blur()
  await expect(form.getByText('Try QA_NODE_OPTIONS')).toBeVisible()

  await form.getByLabel('Key name').fill('QA_USER')
  await form.getByRole('textbox', { name: 'Value' }).fill('quinn')
  await form.getByRole('button', { name: 'Add' }).click()
  await expect(form.getByRole('alert')).toContainText('already has a secret with this key name')
})

test('keeps the lines of a value such as a private key', async ({ engineerApi, signIn, stack }) => {
  const { id } = await createPrivateProject(engineerApi)
  const stg = await createTargetEnvironment(engineerApi, id)
  const page = await signIn('qa_engineer', `/projects/${id}/environments/${stg.id}`)
  const form = await openCreateForm(page)

  await form.getByLabel('Key name').fill('SIGNING_KEY')
  await form.getByRole('checkbox', { name: 'Several lines' }).check()
  await form.getByRole('textbox', { name: 'Value' }).fill('first line\nsecond line\n')
  await form.getByRole('button', { name: 'Add' }).click()

  await expect(secretRow(page, 'SIGNING_KEY')).toBeVisible()
  const path = `/api/v1/projects/${id}/target-environments/${stg.id}/secrets`
  const body = { key: 'SIGNING_KEY', value: 'first line\nsecond line\n' }
  expect(stack.dashboard.sentBodies('POST', path)).toEqual([JSON.stringify(body)])
})

test('deletes a secret', async ({ engineerApi, signIn }) => {
  const { id } = await createPrivateProject(engineerApi)
  const stg = await createTargetEnvironment(engineerApi, id)
  await createSecret(engineerApi, stg, 'QA_USER')
  const page = await signIn('qa_engineer', `/projects/${id}/environments/${stg.id}`)

  await page.getByRole('button', { name: 'Delete QA_USER' }).click()
  const confirmation = page.getByRole('dialog', { name: 'Delete QA_USER?' })
  await confirmation.getByRole('button', { name: 'Delete' }).click()

  await expect(page.getByText('No Environment Secrets yet')).toBeVisible()
})
