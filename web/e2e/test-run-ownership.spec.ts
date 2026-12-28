import type { APIRequestContext, Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import { expectScreen, livePreview } from './support/live-preview'
import { shareProject } from './support/projects'
import { followScreenInput } from './support/runner'
import { launchControllableRun, takeControl } from './support/takeovers'
import { expect, test } from './support/test'
import { createSampleTestRun, createTestRunStage } from './support/test-runs'

const red = '#ff0000'
const blue = '#0000ff'
const ownedByEngineer = 'Only its owner, Quinn Engineer, can control it.'

async function deleteAccount(adminApi: APIRequestContext, email: string) {
  const found = await adminApi.get('/api/v1/users', { params: { search: email } })
  const [user] = (await found.json()).items
  const deleted = await adminApi.delete(`/api/v1/users/${user.id}`)
  expect(deleted.ok(), await deleted.text()).toBe(true)
}

async function expectNoControls(page: Page) {
  for (const name of ['Cancel Test Run', 'Take control', 'Hand back', 'Save Auth State']) {
    await expect(page.getByRole('button', { name })).toHaveCount(0)
  }
}

test('only its owner controls a live Test Run, while everybody else in the Project watches', async ({
  adminApi,
  apiAs,
  engineerApi,
  signIn,
  stack,
}) => {
  const projectOwner = await createAccount(adminApi, newAccount('Olga Owner'), 'qa_engineer')
  const live = await launchControllableRun(await apiAs(projectOwner), stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const owner = await signIn('qa_engineer', live.run.path)
  const member = await signIn('viewer', live.run.path)
  const projectOwnerPage = await signIn(projectOwner, live.run.path)
  const administrator = await signIn('admin', live.run.path)
  const observers = [member, projectOwnerPage, administrator]

  for (const page of observers) {
    await expectScreen(livePreview(page), red)
    // Beside the name of the run, and in the preview, which also has a full size.
    await expect(page.getByText(ownedByEngineer)).toHaveCount(2)
    await expect(livePreview(page)).toContainText(ownedByEngineer)
    await expectNoControls(page)
  }
  await expect(owner.getByText(ownedByEngineer)).toHaveCount(0)
  await expect(livePreview(owner).getByRole('button', { name: 'Save Auth State' })).toBeEnabled()

  await takeControl(owner)
  const input = await followScreenInput(stack.runnerDirectory)
  for (const page of observers) {
    await expect(livePreview(page)).toContainText('Quinn Engineer has control.')
    await expectNoControls(page)
    await livePreview(page).locator('canvas').click({ force: true })
    await page.keyboard.type('no')
  }
  await livePreview(owner).locator('canvas').click()
  await owner.keyboard.type('ok')
  await expect.poll(input.pressedKeys).toEqual(['o', 'k'].map((key) => key.charCodeAt(0)))
  await live.signal('acted')
  await livePreview(owner).getByRole('button', { name: 'Hand back' }).click()
  for (const page of observers) await expectScreen(livePreview(page), blue)

  await owner.getByRole('button', { name: 'Cancel Test Run' }).click()
  for (const page of observers) {
    await expect(page.getByRole('main').getByText('Cancelled', { exact: true })).toBeVisible()
  }
})

test('shows an administrator outside the Project everything that a Test Run left', async ({
  adminApi,
  apiAs,
  signIn,
  stack,
}) => {
  const owner = await createAccount(adminApi, newAccount('Olga Owner'), 'qa_engineer')
  const sample = await createSampleTestRun(await apiAs(owner), stack.runnerDirectory)
  const page = await signIn('admin', sample.run.path)

  await expect(page.getByRole('main')).toContainText('Only its owner, Olga Owner, can control it.')
  await expect(page.getByRole('list', { name: 'Tests' })).toContainText('adds up the cart')

  await page.goto(sample.artifactPath(({ name }) => name === 'run.log'))
  await expect(page.getByLabel('Source of run.log')).toContainText('Running 1 test using 1 worker')
  await page.goto(sample.artifactPath(({ kind }) => kind === 'screenshot'))
  await expect(page.getByRole('img', { name: /Screenshot/ })).toHaveJSProperty('naturalWidth', 640)
  await page.goto(sample.artifactPath(({ kind }) => kind === 'video'))
  await expect(page.locator('video')).toHaveJSProperty('error', null)
  await page.goto(sample.artifactPath(({ contentType }) => contentType.startsWith('text/html')))
  const report = page.frameLocator('iframe[title="Playwright report"]')
  await expect(report.getByText('adds up the cart').first()).toBeVisible()
  await page.goto(sample.artifactPath(({ kind }) => kind === 'trace'))
  const trace = page.frameLocator('iframe[title="Playwright trace viewer"]')
  await expect(trace.getByText('Expect "toBeVisible"').first()).toBeVisible()
})

test('says that a Test Run without an owner is read-only', async ({
  adminApi,
  apiAs,
  signIn,
  stack,
}) => {
  const launcher = await createAccount(adminApi, newAccount('Former Engineer'), 'qa_engineer')
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  await shareProject(adminApi, stage.project.id, launcher)
  const run = await stage.launch({}, await apiAs(launcher))
  await stage.waitUntilOver(run.id)
  await deleteAccount(adminApi, launcher.email)

  const page = await signIn('admin', run.path)

  await expect(page.getByRole('main')).toContainText('by a deleted user')
  await expect(page.getByRole('main')).toContainText('It has no owner, so it is read-only.')
})
