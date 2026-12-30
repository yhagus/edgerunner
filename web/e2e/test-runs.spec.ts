import type { Page } from '@playwright/test'
import { createChatStage } from './support/chats'
import { createSyncedRepository, syncRepository } from './support/projects'
import { createQaAsset } from './support/qa-assets'
import { scriptRunner } from './support/runner'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'
import { createTestRunStage, testEnded, testStarted, testsFound } from './support/test-runs'

function testItem(page: Page, title: string) {
  return page.getByRole('list', { name: 'Tests' }).getByRole('listitem', { name: title })
}

function details(page: Page) {
  return page.getByRole('complementary', { name: 'Details' })
}

/** The name of a mode also has its description. */
function modeRadio(page: Page, mode: string) {
  return page.getByRole('radio', { name: new RegExp(`^${mode} Runs`) })
}

const failureRegion = 'Why the Test Run did not pass'

test('launches chosen Test Specs and follows them until the result', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  await createQaAsset(adminApi, stage.project.id, 'tests/browser/shop/cart.spec.ts', '// test')
  const adding = { title: 'adds an item' }
  const paying = { title: 'pays by card', line: 9 }
  await stage.script([
    testsFound(2),
    testStarted(adding),
    { stdout: '\u001b[32mOpening the shop\u001b[0m' },
    stage.waitFor('first'),
    testEnded(adding, 'passed'),
    testStarted(paying),
    stage.waitFor('second'),
    testEnded({ ...paying, error: 'Error: the total is wrong' }, 'failed'),
  ])

  const page = await signIn('qa_engineer', `/projects/${stage.project.id}`)
  await page
    .getByRole('navigation', { name: 'Project' })
    .getByRole('link', { name: 'Test Runs' })
    .click()
  await page.getByRole('link', { name: 'New Test Run' }).click()
  await page.getByRole('button', { name: 'Choose Test Specs' }).click()
  const picker = page.getByRole('dialog', { name: 'Choose Test Specs' })
  await picker.getByRole('button', { name: 'shop' }).click()
  await picker.getByRole('checkbox', { name: 'tests/browser/shop/cart.spec.ts' }).check()
  await picker.getByRole('button', { name: 'Done' }).click()
  await page.getByLabel('Tags', { exact: true }).fill(stage.tag.slice(1))
  await page.getByLabel('Tags', { exact: true }).press('Enter')
  await page.getByRole('button', { name: 'Start Test Run' }).click()

  // Everything up to the signals shows while the run goes on.
  const progress = page.getByRole('region', { name: 'Progress' })
  await expect(progress).toContainText('0 of 2 tests done')
  await expect(progress.getByRole('list', { name: 'Running now' })).toContainText('adds an item')
  await page.getByRole('tab', { name: 'Output' }).click()
  await expect(page.getByRole('log', { name: 'Output' })).toHaveText('Opening the shop')
  await stage.signal('first')
  await expect(progress).toContainText('1 of 2 tests done')
  await expect(progress.getByRole('list', { name: 'Running now' })).toContainText('pays by card')
  await page.getByRole('tab', { name: 'Tests' }).click()
  await expect(testItem(page, 'adds an item')).toContainText('Passed')
  await stage.signal('second')

  await expect(progress).toBeHidden()
  await expect(page.getByRole('region', { name: failureRegion })).toContainText(
    'At least one test failed.',
  )
  await expect(testItem(page, 'pays by card')).toContainText('Error: the total is wrong')
  await expect(testItem(page, 'pays by card').getByRole('link')).toHaveText(
    'tests/browser/cart.spec.ts:9',
  )
  // The status and title should fit beside each other on a desktop.
  const item = testItem(page, 'adds an item')
  const badge = await item.getByText('Passed', { exact: true }).boundingBox()
  const title = await item.getByText('adds an item', { exact: true }).boundingBox()
  if (!badge || !title) throw new Error('Missing status or title in passed result')
  expect(badge.x + badge.width).toBeLessThanOrEqual(title.x)
  expect(title.y).toBeLessThan(badge.y + badge.height)
  expect(badge.y).toBeLessThan(title.y + title.height)
  await page.setViewportSize({ width: 390, height: 844 })
  await testItem(page, 'pays by card').getByRole('button', { name: 'Details' }).click()
  const dialog = page.getByRole('dialog', { name: 'pays by card' })
  await expect(dialog).toContainText('Error: the total is wrong')
  await expect(dialog).toContainText('tests/browser/cart.spec.ts:9')
  await expect(dialog).toHaveCSS('opacity', '1')
  expect(await dialog.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await page.setViewportSize({ width: 1280, height: 720 })
  await page.getByRole('button', { name: 'Passed 1' }).click()
  await expect(testItem(page, 'pays by card')).toHaveCount(0)
  await expect(testItem(page, 'adds an item')).toBeVisible()
  await expect(details(page)).toContainText('tests/browser/shop/cart.spec.ts')
  await expect(details(page)).toContainText('https://dev.acme.test')

  await page.getByRole('link', { name: 'All Test Runs' }).click()
  await expect(page.getByRole('row').filter({ hasText: 'cart.spec.ts' })).toContainText(
    '1 of 2 passed, 1 failed',
  )
})

test('launches each mode with its own settings', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', `${stage.path}/new`)

  for (const mode of ['Browser, visible', 'API only']) {
    await page.goto(`${stage.path}/new`)
    await modeRadio(page, mode).check()
    await page.getByLabel('Retries').fill('2')
    await page.getByRole('button', { name: 'Start Test Run' }).click()
    await expect(page.getByRole('heading', { name: 'All tests' })).toBeVisible()
    await expect(details(page).getByText(mode, { exact: true })).toBeVisible()
    await expect(details(page)).toContainText('Retries2')
    await expect(page.getByRole('main')).toContainText('Passed 1')
  }

  await page.getByRole('link', { name: 'All Test Runs' }).click()
  await page.getByRole('combobox', { name: 'Mode' }).click()
  await page.getByRole('option', { name: 'API only' }).click()
  await expect(page.getByRole('row').filter({ hasText: 'API only on stg' })).toBeVisible()
  await expect(page.getByRole('row').filter({ hasText: 'Browser, visible' })).toHaveCount(0)
  await page.getByRole('combobox', { name: 'Status' }).click()
  await page.getByRole('option', { name: 'Failed' }).click()
  await expect(page.getByText('No Test Run matches')).toBeVisible()
})

test('records the refs of the code, overridden or unknown', async ({
  adminApi,
  newGitRemote,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const remote = await newGitRemote()
  const synced = await createSyncedRepository(adminApi, stage.project.id, remote.url)
  const unsynced = await adminApi.post(
    `/api/v1/projects/${stage.project.id}/tracked-repositories`,
    {
      data: { name: 'never-synced', remoteUrl: 'https://git.invalid/shop.git' },
    },
  )
  expect(unsynced.status(), await unsynced.text()).toBe(201)

  const page = await signIn('qa_engineer', `${stage.path}/new`)
  const refs = page.getByRole('list', { name: 'Code under test' })
  await expect(refs.getByRole('listitem', { name: 'never-synced' })).toContainText(
    'recorded without a commit',
  )
  await refs.getByRole('button', { name: `Ref of ${synced.name}` }).click()
  await page.getByRole('option', { name: 'feature/login' }).click()
  await expect(refs.getByRole('listitem', { name: synced.name })).toContainText('Instead of main')
  await page.getByRole('button', { name: 'Start Test Run' }).click()

  const recorded = details(page).getByRole('list', { name: 'Code under test, at the launch' })
  await expect(recorded.getByRole('listitem', { name: synced.name })).toContainText(
    'feature/login, chosen for this run',
  )
  await expect(recorded.getByRole('listitem', { name: 'never-synced' })).toContainText(
    'its commit is unknown',
  )
  await expect(page.getByRole('main')).toContainText('Passed 1')
})

test('keeps the chosen refs when a Test Run is launched again, and says which are gone', async ({
  adminApi,
  newGitRemote,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const [kept, changed, removed] = await Promise.all(
    [1, 2, 3].map(async () => {
      const remote = await newGitRemote()
      return { remote, ...(await createSyncedRepository(adminApi, stage.project.id, remote.url)) }
    }),
  )
  if (!kept || !changed || !removed) throw new Error('a Tracked Repository is missing')
  const run = await stage.launch({
    branchOverrides: [kept, changed, removed].map(({ id }) => ({
      repositoryId: id,
      ref: 'feature/login',
    })),
  })
  await stage.waitUntilOver(run.id)
  await changed.remote.deleteBranch('feature/login')
  await syncRepository(adminApi, changed)
  const repositories = `/api/v1/projects/${stage.project.id}/tracked-repositories`
  expect((await adminApi.delete(`${repositories}/${removed.id}`)).ok()).toBe(true)

  const page = await signIn('qa_engineer', run.path)
  await page.getByRole('link', { name: 'Run again' }).click()

  const refs = page.getByRole('list', { name: 'Code under test' })
  await expect(refs.getByRole('listitem', { name: kept.name })).toContainText('Instead of main')
  const gone = refs.getByRole('listitem', { name: changed.name })
  await expect(gone).toContainText('feature/login no longer exists')
  await expect(page.getByText('A Tracked Repository is no longer in this Project')).toBeVisible()
  await gone.getByRole('button', { name: `Ref of ${changed.name}` }).click()
  await page.getByRole('option', { name: 'staging' }).click()
  await expect(gone).toContainText('Instead of main')
  await page.getByRole('button', { name: 'Start Test Run' }).click()

  const recorded = details(page).getByRole('list', { name: 'Code under test, at the launch' })
  await expect(recorded.getByRole('listitem', { name: kept.name })).toContainText(
    'feature/login, chosen for this run',
  )
  await expect(recorded.getByRole('listitem', { name: changed.name })).toContainText(
    'staging, chosen for this run',
  )
})

test('cancels a Test Run and launches the same again', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const slow = { title: 'waits forever' }
  await stage.script([testsFound(3), testStarted(slow), { hang: 'until_cancelled' }])
  const run = await stage.launch({ retries: 1 }, engineerApi)
  const page = await signIn('qa_engineer', run.path)
  await expect(page.getByRole('list', { name: 'Running now' })).toContainText('waits forever')

  await page.getByRole('button', { name: 'Preview report' }).click()
  const preview = page.getByRole('dialog', { name: 'Test Run Report preview' })
  await expect(preview).toContainText('A final report is available after it ends')
  await page.keyboard.press('Escape')

  await page.getByRole('button', { name: 'Cancel Test Run' }).click()

  await expect(page.getByRole('region', { name: failureRegion })).toContainText(
    'The run was cancelled.',
  )
  await expect(testItem(page, 'waits forever')).toContainText('Interrupted')
  await page.getByRole('button', { name: 'Preview report' }).click()
  await expect(preview).toContainText('Execution was cut short')
  await expect(preview).toContainText('N/A')
  await page.keyboard.press('Escape')
  await page.getByRole('link', { name: 'Run again' }).click()
  await expect(page.getByRole('heading', { name: 'New Test Run' })).toBeVisible()
  await expect(page.getByText(stage.tag)).toBeVisible()
  await expect(page.getByLabel('Retries')).toHaveValue('1')
})

test('says in plain words why nothing ran', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const missing = await stage.launch({ files: ['tests/browser/gone.spec.ts'] })
  const page = await signIn('qa_engineer', missing.path)
  const failure = page.getByRole('region', { name: failureRegion })
  await expect(failure).toContainText('A selected Test Spec is not in the QA Assets.')
  await expect(failure).toContainText('tests/browser/gone.spec.ts')

  await stage.script([
    { stderr: '\u001b[31mSyntaxError: cart.spec.ts: Unexpected token\u001b[39m' },
    { exit: 1 },
  ])
  const broken = await stage.launch()
  await page.goto(broken.path)
  await expect(failure).toContainText('Playwright stopped with an error')
  await expect(failure.getByLabel('Last output')).toHaveText(
    'SyntaxError: cart.spec.ts: Unexpected token',
  )
})

test('explains that a runner was lost', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  await stage.script([testsFound(1), testStarted({ title: 'fills the memory' }), { crash: true }])
  const run = await stage.launch()
  const page = await signIn('qa_engineer', run.path)

  await expect(page.getByRole('region', { name: failureRegion })).toContainText(
    'The runner stopped unexpectedly',
  )
  await expect(page.getByRole('main').getByText('Could not finish')).toBeVisible()
})

test('starts from a Test Spec in the QA Assets', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const path = 'tests/browser/stock.spec.ts'
  await createQaAsset(adminApi, stage.project.id, path, '// test')
  const page = await signIn(
    'qa_engineer',
    `/projects/${stage.project.id}/qa-assets?path=${encodeURIComponent(path)}`,
  )

  await page.getByRole('link', { name: `Run ${path}` }).click()

  await expect(page.getByRole('list', { name: 'Chosen Test Specs' })).toContainText(path)
  await expect(modeRadio(page, 'Browser')).toBeChecked()
  await modeRadio(page, 'API only').check()
  await expect(page.getByText('API only does not run every chosen Test Spec')).toBeVisible()
})

test('names a Target Environment that was deleted since', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const old = await createTargetEnvironment(adminApi, stage.project.id, { name: 'old' })
  const run = await stage.launch({ targetEnvironmentId: old.id })
  await stage.waitUntilOver(run.id)
  const deleted = await adminApi.delete(
    `/api/v1/projects/${stage.project.id}/target-environments/${old.id}`,
  )
  expect(deleted.ok(), await deleted.text()).toBe(true)

  const page = await signIn('viewer', run.path)
  await expect(details(page)).toContainText('old (deleted)')
})

test('lets a viewer watch the Test Run of somebody else without any way to change it', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const slow = { title: 'pays slowly' }
  await stage.script([
    testsFound(1),
    testStarted(slow),
    stage.waitFor('end'),
    testEnded(slow, 'passed'),
  ])
  const run = await stage.launch()
  const page = await signIn('viewer', run.path)

  await expect(page.getByRole('list', { name: 'Running now' })).toContainText('pays slowly')
  await expect(page.getByRole('button', { name: 'Cancel Test Run' })).toHaveCount(0)
  await stage.signal('end')
  await expect(testItem(page, 'pays slowly')).toContainText('Passed')
  await expect(page.getByRole('link', { name: 'Run again' })).toHaveCount(0)

  await page.getByRole('link', { name: 'All Test Runs' }).click()
  await expect(page.getByRole('row').filter({ hasText: stage.tag })).toBeVisible()
  await expect(page.getByRole('link', { name: 'New Test Run' })).toHaveCount(0)
  await page.goto(`${stage.path}/new`)
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})

test('links a Test Run of the agent with its Chat Thread', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const stage = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = `Run the smoke tests of ${stage.thread.id}`
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ tool: { name: 'run_playwright_api', input: {} } }, { text: 'They passed.' }],
  })
  await stage.sendPrompt(prompt)
  await stage.waitUntilIdle()

  const page = await signIn(
    'qa_engineer',
    `/projects/${stage.project.id}/test-runs?thread=${stage.thread.id}`,
  )
  const row = page.getByRole('row').filter({ hasText: 'by the agent for' })
  await expect(row).toContainText('API only on dev')
  await row.getByRole('button', { name: 'Details' }).click()
  await expect(page.getByRole('dialog').getByRole('list', { name: 'Tests' })).toBeVisible()
  await page.keyboard.press('Escape')
  await expect(page.getByRole('dialog')).toBeHidden()
  await row.getByRole('link').click()
  await details(page).getByRole('link', { name: 'Chat Thread' }).click()
  await expect(page).toHaveURL(new RegExp(`/chat/${stage.thread.id}$`))
})

test('previews a private summary using the full Test Run counts', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const steps = [testsFound(100)]
  for (let i = 0; i < 100; i++) {
    const item = { title: `test ${i}` }
    steps.push(
      testStarted(item),
      testEnded(item, i < 85 ? 'passed' : i < 90 ? 'failed' : i < 95 ? 'flaky' : 'skipped'),
    )
  }
  await stage.script(steps)
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  const page = await signIn('viewer', run.path)
  await page.getByRole('button', { name: 'Preview report' }).click()
  const preview = page.getByRole('dialog', { name: 'Test Run Report preview' })
  await expect(preview).toContainText('89.47%')
  await expect(preview).toContainText('85 passed')
  await expect(preview).toContainText('5 flaky')
  await expect(preview).toContainText('5 skipped')
  await expect(preview).not.toContainText('tests/browser/cart.spec.ts')
  await expect(preview).not.toContainText('https://')
})
