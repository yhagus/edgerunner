import type { Page } from '@playwright/test'
import { expectScreen, livePreview } from './support/live-preview'
import { createRunPreset, createScheduledRun } from './support/scheduled-runs'
import { expect, test } from './support/test'
import { createTestRunStage, testEnded, testStarted, testsFound } from './support/test-runs'

function presetCard(page: Page, name: string) {
  return page.getByRole('list', { name: 'Run Presets' }).getByRole('listitem', { name })
}

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

function details(page: Page) {
  return page.getByRole('complementary', { name: 'Details' })
}

test('creates a Run Preset, launches it and watches it live', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const buying = { title: 'buys an item' }
  await stage.script([
    testsFound(1),
    testStarted(buying),
    { screen: { color: '#ff0000' } },
    stage.waitFor('over'),
    testEnded(buying, 'passed'),
  ])
  const page = await signIn('qa_engineer', stage.path)

  await page.getByRole('link', { name: 'Run Presets' }).click()
  await expect(page.getByText('No Run Presets yet')).toBeVisible()
  await page.getByRole('link', { name: 'New Run Preset' }).click()
  await page.getByLabel('Name').fill('Smoke on stg')
  await page.getByLabel('Tags').fill(stage.tag)
  await page.getByLabel('Tags').press('Enter')
  await page.getByLabel('Retries').fill('2')
  await page.getByRole('combobox', { name: 'Videos' }).click()
  await page.getByRole('option', { name: 'Always' }).click()
  await page.getByRole('button', { name: 'Create Run Preset' }).click()

  const card = presetCard(page, 'Smoke on stg')
  await expect(card).toContainText(`Tests tagged ${stage.tag} on stg`)
  await expect(card).toContainText('Videos always')
  await card.getByRole('button', { name: 'Run & Watch Live' }).click()

  await expectScreen(livePreview(page), '#ff0000')
  await expect(details(page)).toContainText('ModeBrowser, visible')
  await expect(details(page)).toContainText('Retries2')
  await expect(details(page)).toContainText('RecordingsVideos always')
  await stage.signal('over')
  await expect(page.getByRole('main')).toContainText('Passed 1')

  // The Run Preset itself still runs in the background.
  await page.goto(`${stage.path}/presets`)
  await card.getByRole('button', { name: 'Run Smoke on stg' }).click()
  await expect(details(page).getByText('Browser', { exact: true })).toBeVisible()
  await details(page).getByRole('link', { name: 'Smoke on stg' }).click()
  await expect(page.getByRole('row').filter({ hasText: 'Run Preset Smoke on stg' })).toHaveCount(2)
})

test('edits a Run Preset and saves what a Test Run did as another one', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const files = ['tests/api/cart.spec.ts']
  await createRunPreset(adminApi, stage.environment, {
    name: 'API',
    mode: 'api_only',
    files,
    tags: ['@smoke'],
  })
  const run = await stage.launch({ retries: 3 })
  await stage.waitUntilOver(run.id)

  const page = await signIn('qa_engineer', `${stage.path}/presets`)
  await expect(presetCard(page, 'API')).toContainText('tests/api/cart.spec.ts, tagged @smoke')
  // Without a browser there is nothing to watch.
  await expect(
    presetCard(page, 'API').getByRole('button', { name: 'Run & Watch Live' }),
  ).toHaveCount(0)
  await chooseAction(page, 'API', 'Edit')
  await page.getByLabel('Name').fill('API regression')
  await page.getByRole('button', { name: 'Remove tests/api/cart.spec.ts' }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(presetCard(page, 'API regression')).toContainText('Tests tagged @smoke on stg')

  await page.goto(run.path)
  await page.getByRole('link', { name: 'Save as Run Preset' }).click()
  await page.getByLabel('Name').fill('API regression')
  await page.getByRole('button', { name: 'Create Run Preset' }).click()
  await expect(page.getByRole('alert')).toContainText('Another Run Preset of this Project')
  await page.getByLabel('Name').fill('From a run')
  await page.getByRole('button', { name: 'Create Run Preset' }).click()
  await expect(presetCard(page, 'From a run')).toContainText(`Tests tagged ${stage.tag} on stg`)
  await expect(presetCard(page, 'From a run')).toContainText('Retries3')
})

test('keeps a Run Preset that a Scheduled Run launches, and the Test Runs of a deleted one', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment, { name: 'Regression' })
  const schedule = await createScheduledRun(adminApi, preset, { name: 'Every night' })
  const launched = await adminApi.post(
    `/api/v1/projects/${stage.project.id}/run-presets/${preset.id}/launch`,
    { data: {} },
  )
  expect(launched.status(), await launched.text()).toBe(201)

  const page = await signIn('qa_engineer', `${stage.path}/presets`)
  await expect(presetCard(page, 'Regression')).toContainText('Every night')
  await chooseAction(page, 'Regression', 'Delete')
  const dialog = page.getByRole('dialog', { name: 'Delete Regression?' })
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(dialog.getByRole('alert')).toContainText('Scheduled Runs launch this Run Preset')
  await dialog.getByRole('link', { name: 'Open the Scheduled Runs' }).click()
  await chooseAction(page, schedule.name, 'Delete')
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('No Scheduled Runs yet')).toBeVisible()

  await page.getByRole('link', { name: 'Run Presets' }).click()
  await chooseAction(page, 'Regression', 'Delete')
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('No Run Presets yet')).toBeVisible()
  await page.getByRole('link', { name: 'History' }).click()
  const row = page.getByRole('row').filter({ hasText: 'Run Preset Regression' })
  await row.getByRole('link').click()
  await expect(details(page)).toContainText('Regression (deleted)')
})

test('asks for another Target Environment after it was deleted', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  await createRunPreset(adminApi, stage.environment, { name: 'Smoke' })
  const deleted = await adminApi.delete(
    `/api/v1/projects/${stage.project.id}/target-environments/${stage.environment.id}`,
  )
  expect(deleted.ok(), await deleted.text()).toBe(true)
  const replacement = await adminApi.post(
    `/api/v1/projects/${stage.project.id}/target-environments`,
    {
      data: {
        name: 'uat',
        webBaseUrl: 'https://uat.acme.test',
        apiBaseUrl: 'https://api.uat.acme.test',
      },
    },
  )
  expect(replacement.status(), await replacement.text()).toBe(201)

  const page = await signIn('qa_engineer', `${stage.path}/presets`)
  await expect(presetCard(page, 'Smoke').getByRole('button', { name: 'Run Smoke' })).toBeDisabled()
  await presetCard(page, 'Smoke').getByRole('link', { name: 'Choose another one' }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Choose a Target Environment')).toBeVisible()
  await page.getByRole('combobox', { name: 'Target Environment' }).click()
  await page.getByRole('option', { name: 'uat' }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(presetCard(page, 'Smoke').getByRole('button', { name: 'Run Smoke' })).toBeEnabled()
})

test('shows Run Presets to a viewer without any way to change or launch them', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment, { name: 'Smoke' })
  const page = await signIn('viewer', `${stage.path}/presets`)

  await expect(presetCard(page, 'Smoke')).toContainText('All tests on stg')
  await expect(page.getByRole('button', { name: /^Run/ })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'New Run Preset' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Actions for Smoke' }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Show its Test Runs'])
  await page.goto(`${stage.path}/presets/${preset.id}`)
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})
