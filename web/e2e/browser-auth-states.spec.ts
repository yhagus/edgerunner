import type { Page } from '@playwright/test'
import { recordApiResponses } from './support/api-responses'
import { livePreview } from './support/live-preview'
import { runnerRequests } from './support/runner'
import { createRunPreset } from './support/scheduled-runs'
import { launchControllableRun, saveAuthState, takeControl } from './support/takeovers'
import { expect, test } from './support/test'

/** A browser session with this value in its only cookie. */
function sessionWith(value: string) {
  const cookie = { name: 'session', value, domain: 'dev.acme.test', path: '/', expires: -1 }
  return { cookies: [{ ...cookie, httpOnly: true, secure: true, sameSite: 'Lax' }], origins: [] }
}

function stateRow(page: Page, label: string) {
  return page.getByRole('table', { name: 'Browser Auth States' }).getByRole('row').filter({
    hasText: label,
  })
}

async function save(page: Page, label: string) {
  await page.getByRole('button', { name: 'Save Auth State' }).click()
  const dialog = page.getByRole('dialog', { name: 'Save Auth State' })
  await dialog.getByLabel('Label').fill(label)
  await dialog.getByRole('button', { name: 'Save' }).click()
  return dialog
}

function details(page: Page) {
  return page.getByRole('complementary', { name: 'Details' })
}

test('saves the login of a live browser, and Test Runs start signed in with it', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const secret = 'e2e-only-session-cookie'
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
    authState: sessionWith(secret),
  })
  const page = await signIn('qa_engineer')
  const apiResponses = recordApiResponses(page)
  await page.goto(live.run.path)
  await takeControl(page)
  await save(page, 'Admin with SSO')
  await expect(page.getByText('Saved Admin with SSO for stg', { exact: true })).toBeVisible()
  await expect(livePreview(page)).toContainText('You have control.')

  // The same label again asks first, also in full size.
  await livePreview(page).getByRole('button', { name: 'full size' }).click()
  const dialog = await save(page, 'Admin with SSO')
  await expect(dialog.getByRole('alert')).toContainText('Admin with SSO exists already')
  await dialog.getByRole('button', { name: 'Replace' }).click()
  await expect(dialog).toBeHidden()
  await page.keyboard.press('Escape')
  await live.signal('acted')
  await livePreview(page).getByRole('button', { name: 'Hand back' }).click()
  await live.signal('over')
  await live.waitUntilOver(live.run.id)

  await page.goto(`/projects/${live.project.id}/environments/${live.environment.id}`)
  await expect(stateRow(page, 'Admin with SSO')).toHaveCount(1)
  await expect(stateRow(page, 'Admin with SSO')).toContainText('1 cookie, storage of 0 sites')
  await expect(stateRow(page, 'Admin with SSO')).toContainText('by Quinn Engineer')

  await page.goto(`${live.path}/new`)
  await page.getByRole('combobox', { name: 'Browser Auth State' }).click()
  await page.getByRole('option', { name: 'Admin with SSO' }).click()
  await page.getByLabel('Tags').fill('@signed-in')
  await page.getByLabel('Tags').press('Enter')
  await page.getByRole('button', { name: 'Start Test Run' }).click()
  await expect(details(page)).toContainText('Signed in withAdmin with SSO')
  await page.getByRole('link', { name: 'Run again' }).click()
  await expect(page.getByRole('combobox', { name: 'Browser Auth State' })).toHaveText(
    'Admin with SSO',
  )
  await page.getByRole('button', { name: 'Start Test Run' }).click()
  await expect(details(page)).toContainText('Signed in withAdmin with SSO')

  const requests = await runnerRequests(stack.runnerDirectory, '@signed-in')
  expect(requests.length).toBeGreaterThan(0)
  for (const { files } of requests) expect(files['auth-state.json']).toContain(secret)
  const answers = (await apiResponses()).join('\n')
  expect(answers).toContain('Admin with SSO')
  expect(answers).not.toContain(secret)
})

test('offers only the logins of the chosen Target Environment', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory)
  await saveAuthState(adminApi, live.run, 'Admin')
  await adminApi.post(`/api/v1/projects/${live.project.id}/target-environments`, {
    data: { name: 'dev', webBaseUrl: 'https://a.test', apiBaseUrl: 'https://a.test' },
  })
  const page = await signIn('qa_engineer', `${live.path}/new`)
  const states = page.getByRole('combobox', { name: 'Browser Auth State' })
  await states.click()
  await page.getByRole('option', { name: 'Admin' }).click()

  await page.getByRole('combobox', { name: 'Target Environment' }).click()
  await page.getByRole('option', { name: 'dev' }).click()
  await expect(states).toHaveText('None, start signed out')
  await expect(page.getByText('None is saved for this Target Environment yet')).toBeVisible()
  await states.click()
  await expect(page.getByRole('option')).toHaveText(['None, start signed out'])
  await live.signal('acted')
  await live.signal('over')
})

test('deleting a login names the Run Presets that stop working until they are changed', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory)
  const state = await saveAuthState(adminApi, live.run, 'Admin')
  await createRunPreset(adminApi, live.environment, { name: 'Smoke', authStateId: state.id })
  const page = await signIn(
    'qa_engineer',
    `/projects/${live.project.id}/environments/${live.environment.id}`,
  )
  await expect(stateRow(page, 'Admin')).toContainText('Smoke')
  await page.getByRole('button', { name: 'Delete Admin' }).click()
  const dialog = page.getByRole('dialog', { name: 'Delete Admin?' })
  await expect(dialog).toContainText('until they get another one or none: Smoke.')
  await dialog.getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('No Browser Auth States yet')).toBeVisible()

  await page.goto(`${live.path}/presets`)
  const card = page.getByRole('listitem', { name: 'Smoke' })
  await expect(card).toContainText('Its Browser Auth State Admin was deleted, so it cannot run.')
  await expect(card.getByRole('button', { name: 'Run Smoke' })).toBeDisabled()
  await card.getByRole('link', { name: 'Choose another one, or none' }).click()
  await expect(page.getByText('Admin was deleted', { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByText('Choose another Browser Auth State, or none')).toHaveCount(2)
  await page.getByRole('combobox', { name: 'Browser Auth State' }).click()
  await page.getByRole('option', { name: 'None, start signed out' }).click()
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(card.getByRole('button', { name: 'Run Smoke' })).toBeEnabled()
  await live.signal('acted')
  await live.signal('over')
})

test('a viewer sees the labels and who has control, and can change nothing', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory)
  await saveAuthState(adminApi, live.run, 'Admin')
  const page = await signIn('viewer', live.run.path)
  await expect(livePreview(page)).toContainText('Nobody has control of the browser.')
  await expect(livePreview(page).getByRole('button', { name: 'Take control' })).toBeHidden()
  await expect(livePreview(page).getByRole('button', { name: 'Save Auth State' })).toBeHidden()

  await page.goto(`/projects/${live.project.id}/environments/${live.environment.id}`)
  await expect(stateRow(page, 'Admin')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Delete Admin' })).toBeHidden()
  await live.signal('acted')
  await live.signal('over')
})
