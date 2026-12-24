import type { Page } from '@playwright/test'
import { expect, test } from './support/test'

// A server of its own, because the limits hold for everything that runs on it.
test.use({ serverSettings: { RUNNER_MAX_CONCURRENT: '3', RUNNER_TURN_TIMEOUT: '90m' } })

const limitsPath = '/admin/runner-settings'

async function saveLimits(page: Page) {
  await page.getByRole('button', { name: 'Save' }).click()
}

test('an administrator replaces the configuration of the server', async ({ adminApi, signIn }) => {
  const page = await signIn('admin')
  await page.getByRole('link', { name: 'Runner limits' }).click()
  const main = page.getByRole('main')
  await expect(main).toContainText('still come from the RUNNER_* configuration')
  await expect(page.getByLabel('Runners at once')).toHaveValue('3')
  await expect(page.getByLabel('Longest turn')).toHaveValue('1 h 30 min')
  await expect(main).toContainText('With a limit of 3, up to 6 containers can exist.')

  await page.getByLabel('Runners at once').fill('4')
  await page.getByLabel('Longest turn').fill('45m')
  await page.getByLabel('Budget').fill('2.5')
  await saveLimits(page)

  await expect(main).toContainText('no longer counts')
  await expect(main).toContainText('With a limit of 4, up to 8 containers can exist.')
  await page.reload()
  await expect(page.getByLabel('Longest turn')).toHaveValue('45 min')
  await expect(page.getByLabel('Budget')).toHaveValue('2.5')
  expect(await (await adminApi.get('/api/v1/runner-settings')).json()).toMatchObject({
    maxConcurrent: 4,
    turnTimeoutSeconds: 2700,
    maxPromptBudgetUsd: 2.5,
  })
})

test('explains which values are not possible and keeps them', async ({ adminApi, signIn }) => {
  const read = async () => (await adminApi.get('/api/v1/runner-settings')).json()
  const before = await read()
  const page = await signIn('admin', limitsPath)

  await page.getByLabel('Runners at once').fill('101')
  await page.getByLabel('Longest turn').fill('20')
  await page.getByLabel('Longest Test Run').fill('9 h')
  await page.getByLabel('Calls to the model').fill('0')
  await saveLimits(page)

  await expect(page.getByText('Use a whole number from 1 to 100', { exact: true })).toBeVisible()
  await expect(page.getByText('Write a time with its unit')).toBeVisible()
  await expect(page.getByText('Use at most 8 hours')).toBeVisible()
  await expect(page.getByText('Use a whole number from 1 to 1000', { exact: true })).toBeVisible()
  await expect(page.getByLabel('Longest Test Run')).toHaveValue('9 h')
  expect(await read()).toEqual(before)

  await page.getByRole('link', { name: 'Users' }).click()
  const question = page.getByRole('dialog', { name: 'Discard unsaved changes?' })
  await question.getByRole('button', { name: 'Discard changes' }).click()
  await expect(page).toHaveURL('/admin/users')
})

test('is closed to everyone but administrators', async ({ signIn }) => {
  const page = await signIn('qa_engineer')
  const navigation = page.getByRole('navigation', { name: 'Main' })
  await expect(navigation.getByRole('link', { name: 'Projects' })).toBeVisible()
  await expect(navigation.getByRole('link', { name: 'Runner limits' })).toHaveCount(0)

  await page.goto(limitsPath)
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})
