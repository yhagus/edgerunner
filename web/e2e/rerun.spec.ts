import type { APIRequestContext, Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import { createPrivateProject } from './support/projects'
import { launchControllableRun, saveAuthState } from './support/takeovers'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'
import { createTestRunStage } from './support/test-runs'

function details(page: Page) {
  return page.getByRole('complementary', { name: 'Details' })
}

async function readRun(api: APIRequestContext, projectId: string, runId: string) {
  const answer = await api.get(`/api/v1/projects/${projectId}/test-runs/${runId}`)
  expect(answer.status(), await answer.text()).toBe(200)
  return answer.json()
}

/** A finished Test Run of the administrator, signed in with the Browser Auth State "QA user". */
async function createSignedInRun(adminApi: APIRequestContext, runnerDirectory: string) {
  const live = await launchControllableRun(adminApi, runnerDirectory)
  const authState = await saveAuthState(adminApi, live.run, 'QA user')
  await live.signal('acted')
  await live.signal('over')
  const run = await live.launch({ authStateId: authState.id })
  await live.waitUntilOver(run.id)
  const environmentPath = `/api/v1/projects/${live.project.id}/target-environments/${live.environment.id}`
  return {
    ...live,
    run,
    environmentPath,
    authStatePath: `${environmentPath}/auth-states/${authState.id}`,
  }
}

async function remove(api: APIRequestContext, path: string) {
  const deleted = await api.delete(path)
  expect(deleted.ok(), await deleted.text()).toBe(true)
}

test('runs the configuration of a colleague again, as a Test Run of its own', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const source = await stage.launch({
    mode: 'ui_live',
    retries: 1,
    slowMotionMs: 300,
    capture: { trace: 'on_failure', video: 'off', screenshots: 'on' },
  })
  await stage.waitUntilOver(source.id)
  const sourceBefore = await readRun(adminApi, stage.project.id, source.id)
  await stage.script([{ hang: 'until_cancelled' }])
  const colleague = await signIn('qa_engineer', source.path)

  await colleague.getByRole('link', { name: 'Run again' }).click()

  await expect(colleague.getByText('It will belong to you')).toBeVisible()
  await expect(colleague.getByRole('combobox', { name: 'Traces' })).toHaveText('Only on failure')
  await expect(colleague.getByRole('combobox', { name: 'Videos' })).toHaveText('Never')
  await expect(colleague.getByRole('combobox', { name: 'Screenshots' })).toHaveText('Always')
  await expect(colleague.getByText('waits 300 ms before each action')).toBeVisible()
  await colleague.getByRole('button', { name: 'Start Test Run' }).click()

  await expect(details(colleague)).toBeVisible()
  await expect(colleague).not.toHaveURL(new RegExp(source.id))
  await expect(colleague.getByRole('main')).toContainText('by Quinn Engineer')
  await expect(details(colleague)).toContainText('Slow motion300 ms before each action')
  await expect(details(colleague)).toContainText(
    'RecordingsTraces only on failure, videos never, screenshots always',
  )
  await expect(details(colleague)).toContainText('Retries1')

  const launcher = await signIn('admin', new URL(colleague.url()).pathname)
  await expect(launcher.getByRole('main')).toContainText(
    'Only its owner, Quinn Engineer, can control it.',
  )
  await expect(launcher.getByRole('button', { name: 'Cancel Test Run' })).toHaveCount(0)
  await colleague.getByRole('button', { name: 'Cancel Test Run' }).click()
  await expect(colleague.getByRole('main').getByText('Cancelled', { exact: true })).toBeVisible()

  await colleague.goto(source.path)
  await expect(colleague.getByRole('main')).toContainText('by Administrator')
  await expect(colleague.getByText('can control it')).toHaveCount(0)
  expect(await readRun(adminApi, stage.project.id, source.id)).toEqual(sourceBefore)
  const refused = await engineerApi.post(
    `/api/v1/projects/${stage.project.id}/test-runs/${source.id}/cancel`,
    { data: {} },
  )
  expect(refused.status()).toBe(403)
})

test('does not launch with a Browser Auth State that was deleted meanwhile', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const source = await createSignedInRun(adminApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', source.run.path)
  await page.getByRole('link', { name: 'Run again' }).click()
  const states = page.getByRole('combobox', { name: 'Browser Auth State' })
  await expect(states).toHaveText('QA user')
  await remove(adminApi, source.authStatePath)

  await page.getByRole('button', { name: 'Start Test Run' }).click()

  await expect(page.getByRole('alert')).toBeVisible()
  await expect(page.getByText('QA user was deleted')).toBeVisible()
  await expect(page.getByRole('heading', { name: 'New Test Run' })).toBeVisible()
  await states.click()
  await page.getByRole('option', { name: 'None, start signed out' }).click()
  await page.getByRole('button', { name: 'Start Test Run' }).click()
  await expect(details(page)).toBeVisible()
  await expect(details(page)).not.toContainText('Signed in with')
})

test('asks for another Target Environment when that of the Test Run was deleted', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const source = await createSignedInRun(adminApi, stack.runnerDirectory)
  await createTargetEnvironment(adminApi, source.project.id, { name: 'dev', isDefault: true })
  await remove(adminApi, source.environmentPath)
  const page = await signIn('qa_engineer', source.run.path)

  await page.getByRole('link', { name: 'Run again' }).click()

  await expect(page.getByText('The Target Environment stg was deleted')).toBeVisible()
  await page.getByRole('button', { name: 'Start Test Run' }).click()
  await expect(page.getByText('Choose a Target Environment', { exact: true })).toBeVisible()
  await page.getByRole('combobox', { name: 'Target Environment' }).click()
  await page.getByRole('option', { name: 'dev' }).click()
  await expect(page.getByText('The Target Environment stg was deleted')).toHaveCount(0)
  await page.getByRole('button', { name: 'Start Test Run' }).click()
  await expect(details(page)).toContainText('Target Environmentdev')
})

test('offers no launch to those who only observe the Project', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const owner = await createAccount(adminApi, newAccount('Olga Owner'), 'qa_engineer')
  const ownerApi = await apiAs(owner)
  const project = await createPrivateProject(ownerApi)
  const environment = await createTargetEnvironment(ownerApi, project.id)
  const created = await ownerApi.post(`/api/v1/projects/${project.id}/test-runs`, {
    data: { targetEnvironmentId: environment.id, mode: 'api_only' },
  })
  expect(created.status(), await created.text()).toBe(201)
  const run = await created.json()
  const runsPath = `/projects/${project.id}/test-runs`

  const ownerPage = await signIn(owner, `${runsPath}/${run.id}`)
  await expect(ownerPage.getByRole('link', { name: 'Run again' })).toBeVisible()
  const administrator = await signIn('admin', `${runsPath}/${run.id}`)
  await expect(administrator.getByRole('main')).toContainText('by Olga Owner')
  await expect(administrator.getByRole('main')).toContainText('Passed 1')
  await expect(administrator.getByRole('link', { name: 'Run again' })).toHaveCount(0)
  await administrator.goto(`${runsPath}/new`)
  await expect(administrator.getByText('You do not have access to this page')).toBeVisible()
})
