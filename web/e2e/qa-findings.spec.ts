import { readFile, rm } from 'node:fs/promises'
import { join } from 'node:path'
import type { Page } from '@playwright/test'
import { createChatStage } from './support/chats'
import { createProject, createSyncedRepository } from './support/projects'
import { createQaFinding } from './support/qa-findings'
import { scriptRunner } from './support/runner'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'
import { createSampleTestRun } from './support/test-runs'

const cart = 'const price = 5\nconst discount = 1\nconst total = price\nexport { total }\n'

function codeItem(page: Page, location: string) {
  return page.getByRole('list', { name: 'Code' }).getByRole('listitem', { name: location })
}

function details(page: Page) {
  return page.getByRole('complementary', { name: 'Details' })
}

function row(page: Page, title: string) {
  return page.getByRole('row').filter({ hasText: title })
}

async function choose(page: Page, field: string, option: string) {
  await page.getByRole('combobox', { name: field }).click()
  await page.getByRole('option', { name: option }).click()
}

test('records a defect with its code and evidence, which open from there', async ({
  adminApi,
  newGitRemote,
  signIn,
  stack,
}) => {
  const { project, run } = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const remote = await newGitRemote()
  const commit = await remote.commit('staging', { 'src/cart.ts': cart })
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)

  const page = await signIn('qa_engineer', `/projects/${project.id}`)
  await page
    .getByRole('navigation', { name: 'Project' })
    .getByRole('link', { name: 'QA Findings' })
    .click()
  await page.getByRole('link', { name: 'New QA Finding' }).click()
  // The search field of the list has the same label.
  await expect(page.getByRole('heading', { name: 'New QA Finding' })).toBeVisible()
  await page.getByLabel('Title').fill('The total ignores the discount')
  await choose(page, 'Severity', 'Critical')
  await page.getByLabel('Description').fill('Expected 4.\n<b>Got 5</b>')
  await page.getByRole('button', { name: 'Add step' }).click()
  await page.getByRole('textbox', { name: 'Step 1' }).fill('Add an item')
  await page.getByRole('button', { name: 'Add step' }).click()
  await page.getByRole('textbox', { name: 'Step 2' }).fill('Enter a discount')

  await page.getByRole('button', { name: 'Add code' }).click()
  const picker = page.getByRole('dialog', { name: 'Add code' })
  await picker.getByRole('button', { name: /^Branch, tag or commit/ }).click()
  await page.getByRole('option', { name: 'staging' }).click()
  await picker.getByRole('treeitem', { name: 'src' }).click()
  await picker.getByRole('treeitem', { name: 'cart.ts' }).click()
  await picker.getByText('2', { exact: true }).click()
  await picker.getByText('3', { exact: true }).click({ modifiers: ['Shift'] })
  await picker.getByRole('button', { name: 'Add these lines' }).click()
  await expect(page.getByRole('list', { name: 'Code references' })).toContainText('Lines 2 to 3')

  await page.getByRole('button', { name: 'Test Run', exact: true }).click()
  await page.getByRole('option', { name: /Tests tagged/ }).click()
  await expect(page.getByRole('combobox', { name: 'Target Environment' })).toHaveText('stg')
  await page.getByRole('button', { name: 'Test Artifacts' }).click()
  await page.getByRole('option', { name: 'Playwright report' }).click()
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'Create QA Finding' }).click()

  await expect(page.getByRole('heading', { name: 'The total ignores the discount' })).toBeVisible()
  await expect(page.getByText('<b>Got 5</b>')).toBeVisible()
  await expect(page.getByRole('list', { name: 'Steps to reproduce' })).toContainText(
    'Add an itemEnter a discount',
  )
  const code = codeItem(page, 'src/cart.ts:2-3')
  await expect(code).toContainText(`${repository.name}, staging at ${commit.slice(0, 8)}`)
  await expect(code.getByRole('textbox')).toHaveText('const discount = 1const total = price')

  await code.getByRole('link').click()
  await expect(page).toHaveURL(new RegExp(`ref=${commit}&path=src/cart\\.ts&line=2-3$`))
  await expect(
    page.getByRole('textbox', { name: 'Source of src/cart.ts' }).locator('[aria-current]'),
  ).toHaveText(['const discount = 1', 'const total = price'])
  await page.goBack()
  await details(page).getByRole('list', { name: 'Test Artifacts' }).getByRole('link').click()
  await expect(page.getByTitle('Playwright report')).toBeVisible()
  await page.goBack()
  await details(page)
    .getByRole('link', { name: /^Browser/ })
    .click()
  await expect(page).toHaveURL(new RegExp(`${run.path}$`))
})

test('filters the list by severity, status and title', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaFinding(adminApi, project.id, { title: 'Slow cart', severity: 'low' })
  await createQaFinding(adminApi, project.id, { title: 'Wrong total', severity: 'critical' })
  await createQaFinding(adminApi, project.id, {
    title: 'Lost cart',
    severity: 'critical',
    status: 'resolved',
  })
  const page = await signIn('viewer', `/projects/${project.id}/qa-findings`)

  await page.getByRole('searchbox', { name: 'Title' }).fill('CART')
  await expect(row(page, 'Wrong total')).toHaveCount(0)
  await choose(page, 'Severity', 'Critical')
  await expect(row(page, 'Slow cart')).toHaveCount(0)
  await expect(row(page, 'Lost cart')).toBeVisible()

  // The address holds the filters.
  await page.reload()
  await expect(row(page, 'Lost cart')).toBeVisible()
  await expect(row(page, 'Wrong total')).toHaveCount(0)
  await expect(row(page, 'Slow cart')).toHaveCount(0)
  await choose(page, 'Status', 'Open')
  await expect(page.getByText('No QA Finding matches')).toBeVisible()
  await page.getByRole('link', { name: 'Show all QA Findings' }).click()
  await expect(page.getByRole('searchbox', { name: 'Title' })).toHaveValue('')
  await expect(row(page, 'Slow cart')).toBeVisible()
})

test('pages through many findings', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createQaFinding(adminApi, project.id, { title: 'The oldest one' })
  await Promise.all(
    Array.from({ length: 20 }, (_, index) =>
      createQaFinding(adminApi, project.id, { title: `Later ${index}` }),
    ),
  )
  const page = await signIn('viewer', `/projects/${project.id}/qa-findings`)
  await expect(page.getByText('21 QA Findings')).toBeVisible()
  await expect(row(page, 'The oldest one')).toHaveCount(0)

  await page.getByRole('link', { name: 'Page 2' }).click()

  await expect(row(page, 'The oldest one')).toBeVisible()
  await expect(page).toHaveURL(/page=2$/)
})

test('edits and deletes a finding', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await createTargetEnvironment(adminApi, project.id, { name: 'stg' })
  const finding = await createQaFinding(adminApi, project.id, {
    title: 'Wrong total',
    steps: ['Pay', 'Open the cart'],
  })
  const page = await signIn('qa_engineer', finding.path)

  await page.getByRole('link', { name: 'Edit' }).click()
  await page.getByLabel('Title').fill('Wrong total after paying')
  await choose(page, 'Status', 'In progress')
  await choose(page, 'Target Environment', 'stg')
  await page.getByRole('button', { name: 'Move step 2 up' }).click()
  await page.getByRole('link', { name: 'Back to the QA Finding' }).click()
  const question = page.getByRole('dialog', { name: 'Discard unsaved changes?' })
  await question.getByRole('button', { name: 'Cancel' }).click()
  await page.getByRole('button', { name: 'Save changes' }).click()

  await expect(page.getByRole('heading', { name: 'Wrong total after paying' })).toBeVisible()
  await expect(page.getByRole('main')).toContainText('In progress')
  await expect(details(page)).toContainText('stg')
  await expect(page.getByRole('list', { name: 'Steps to reproduce' })).toHaveText(
    'Open the cartPay',
  )

  await page.getByRole('button', { name: 'Delete' }).click()
  await page.getByRole('button', { name: 'Delete QA Finding' }).click()
  await expect(page.getByText('No QA Findings yet')).toBeVisible()
})

test('shows what the form and the API refuse at the field', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const project = await createProject(adminApi)
  const remote = await newGitRemote()
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)
  // The last sync did not see this commit yet.
  const lateCommit = await remote.commit('main', { 'src/late.ts': 'export {}\n' })
  const formOf = (code: { ref: string; path: string; line: string }) =>
    `/projects/${project.id}/qa-findings/new?${new URLSearchParams({ repo: repository.id, ...code })}`
  const page = await signIn(
    'qa_engineer',
    formOf({ ref: lateCommit, path: 'src/late.ts', line: '1' }),
  )
  const references = page.getByRole('list', { name: 'Code references' })
  const submit = page.getByRole('button', { name: 'Create QA Finding' })

  await page.getByRole('button', { name: 'Add step' }).click()
  await submit.click()
  await expect(page.getByText('Enter a title')).toBeVisible()
  await expect(page.getByText('Choose a severity')).toBeVisible()
  await expect(page.getByText('Describe this step, or remove it')).toBeVisible()

  await page.getByRole('button', { name: 'Remove step 1' }).click()
  await page.getByLabel('Title').fill('Late')
  await choose(page, 'Severity', 'Low')
  await submit.click()
  await expect(references).toContainText(
    `Commit ${lateCommit.slice(0, 8)}Must be the SHA of a commit in the repository`,
  )

  await page.goto(formOf({ ref: repository.lastSyncedCommit, path: 'src/cart.ts', line: '1-9' }))
  await page.getByLabel('Title').fill('Too long')
  await choose(page, 'Severity', 'Low')
  await submit.click()
  await expect(references).toContainText(/Lines 1 to 9\S/)
})

test('starts from lines in the Repository Explorer', async ({ adminApi, newGitRemote, signIn }) => {
  const project = await createProject(adminApi)
  const remote = await newGitRemote()
  await remote.commit('main', { 'src/cart.ts': cart })
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)
  const query = new URLSearchParams({ repo: repository.id, path: 'src/cart.ts', line: '3' })
  const page = await signIn('qa_engineer', `/projects/${project.id}/explorer?${query}`)

  await page.getByRole('link', { name: 'New QA Finding' }).click()

  const reference = page.getByRole('list', { name: 'Code references' })
  await expect(reference).toContainText('src/cart.ts')
  await expect(reference).toContainText('Line 3')
  await expect(reference).toContainText('Branch main')
  await page.getByLabel('Title').fill('No discount')
  await choose(page, 'Severity', 'High')
  await page.getByRole('button', { name: 'Create QA Finding' }).click()
  await expect(codeItem(page, 'src/cart.ts:3')).toContainText('const total = price')
})

test('starts from a Test Artifact', async ({ adminApi, signIn, stack }) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn(
    'qa_engineer',
    sample.artifactPath(({ kind }) => kind === 'video'),
  )

  await page.getByRole('link', { name: 'New QA Finding' }).click()

  await expect(page.getByRole('button', { name: 'Test Run', exact: true })).toContainText('Browser')
  await expect(page.getByRole('combobox', { name: 'Target Environment' })).toHaveText('stg')
  await expect(page.getByRole('list', { name: 'Chosen Test Artifacts' })).toContainText('.webm')
})

test('a user reviews a draft of the agent', async ({ adminApi, newGitRemote, signIn, stack }) => {
  const stage = await createChatStage(adminApi)
  const remote = await newGitRemote()
  await remote.commit('main', { 'src/cart.ts': cart })
  const repository = await createSyncedRepository(adminApi, stage.project.id, remote.url)
  const prompt = `Look for defects in ${stage.thread.id}`
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      {
        tool: {
          name: 'create_qa_finding_draft',
          input: {
            title: 'The total ignores the discount',
            severity: 'high',
            steps: ['Enter a discount'],
            codeReferences: [{ repository: repository.name, path: 'src/cart.ts', startLine: 3 }],
          },
        },
      },
      { text: 'I drafted one.' },
    ],
  })
  await stage.sendPrompt(prompt)
  await stage.waitUntilIdle()

  const page = await signIn('qa_engineer', `/projects/${stage.project.id}/qa-findings`)
  await expect(row(page, 'The total ignores the discount')).toContainText(
    'Drafted by the agent, not reviewed',
  )
  await page.getByRole('link', { name: 'The total ignores the discount' }).click()
  const review = page.getByRole('region', { name: 'Review of the draft' })
  await expect(review).toContainText('nobody has reviewed it yet')
  await expect(codeItem(page, 'src/cart.ts:3')).toContainText('const total = price')
  await expect(details(page)).toContainText('dev')

  await review.getByRole('button', { name: 'Accept as open' }).click()

  await expect(review).toBeHidden()
  await expect(page.getByRole('main').getByText('Open', { exact: true })).toBeVisible()
  await page
    .getByRole('main')
    .getByRole('link', { name: /^Chat Thread/ })
    .click()
  await expect(page).toHaveURL(new RegExp(`${stage.path}$`))
})

test('a viewer reads and exports a finding but changes nothing', async ({
  adminApi,
  newGitRemote,
  signIn,
}) => {
  const project = await createProject(adminApi)
  const remote = await newGitRemote()
  const commit = await remote.commit('main', { 'src/cart.ts': cart })
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)
  const finding = await createQaFinding(adminApi, project.id, {
    status: 'draft',
    steps: ['Enter a discount'],
    codeReferences: [
      { repositoryId: repository.id, path: 'src/cart.ts', startLine: 2, endLine: 3 },
    ],
  })
  const page = await signIn('viewer', finding.path)
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write'])

  await page.getByRole('button', { name: 'Copy as Markdown' }).click()
  await expect(page.getByText('Copied the report as Markdown', { exact: true })).toBeVisible()
  const markdown = await page.evaluate(() => navigator.clipboard.readText())
  expect(markdown).toContain('# The total is wrong\n')
  expect(markdown).toContain('- **Severity:** High\n')
  expect(markdown).toContain('1. Enter a discount\n')
  expect(markdown).toContain(`${repository.name}@${commit} src/cart.ts:2-3`)
  const downloading = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download as Markdown' }).click()
  const download = await downloading
  expect(download.suggestedFilename()).toBe(`qa-finding-${finding.id}.md`)
  expect(await readFile(await download.path(), 'utf8')).toBe(markdown)

  for (const name of ['Edit', 'Delete', 'Accept as open', 'Dismiss']) {
    await expect(page.getByText(name, { exact: true })).toHaveCount(0)
  }
  await page.getByRole('link', { name: 'All QA Findings' }).click()
  await expect(row(page, 'The total is wrong')).toBeVisible()
  await expect(page.getByRole('link', { name: 'New QA Finding' })).toHaveCount(0)
  for (const path of [`/projects/${project.id}/qa-findings/new`, `${finding.path}/edit`]) {
    await page.goto(path)
    await expect(page.getByText('You do not have access to this page')).toBeVisible()
  }
})

test('keeps code whose commit or repository is gone, also through an edit', async ({
  adminApi,
  newGitRemote,
  signIn,
  stack,
}) => {
  const project = await createProject(adminApi)
  const remote = await newGitRemote()
  await remote.commit('fix/discount', { 'src/cart.ts': cart })
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)
  const finding = await createQaFinding(adminApi, project.id, {
    codeReferences: [
      { repositoryId: repository.id, branch: 'fix/discount', path: 'src/cart.ts', startLine: 3 },
    ],
  })
  const repositoryPath = `/api/v1/projects/${project.id}/tracked-repositories/${repository.id}`

  // A mirror that is downloaded afresh lacks the commits of deleted branches.
  await remote.deleteBranch('fix/discount')
  await rm(join(stack.storage, 'mirrors', repository.id), { recursive: true })
  const synced = await adminApi.post(`${repositoryPath}/sync`, { data: {} })
  expect(synced.ok(), await synced.text()).toBe(true)
  await expect
    .poll(async () => (await (await adminApi.get(repositoryPath)).json()).syncStatus)
    .toBe('synced')
  const page = await signIn('qa_engineer', finding.path)
  const code = codeItem(page, 'src/cart.ts:3')
  await expect(code).toContainText('This commit is no longer in the Tracked Repository.')
  await expect(code).toContainText('const total = price')
  await expect(code.getByRole('link')).toHaveCount(0)

  const deleted = await adminApi.delete(repositoryPath)
  expect(deleted.ok(), await deleted.text()).toBe(true)
  await page.reload()
  await expect(code).toContainText('The Tracked Repository was deleted')

  await page.getByRole('link', { name: 'Edit' }).click()
  await expect(page.getByRole('list', { name: 'Code references' })).toContainText('(deleted)')
  await page.getByLabel('Title').fill('Still wrong')
  await page.getByRole('button', { name: 'Save changes' }).click()
  await expect(page.getByRole('heading', { name: 'Still wrong' })).toBeVisible()
  await expect(code).toContainText('const total = price')
})

test('says that a Test Run and Test Artifact are gone', async ({ adminApi, signIn, stack }) => {
  const { artifacts, project, run } = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const log = (await artifacts(run.id)).find(({ name }) => name === 'run.log')
  const finding = await createQaFinding(adminApi, project.id, {
    testRunId: run.id,
    artifactIds: [log?.id ?? ''],
  })
  const page = await signIn('viewer')
  // Neither can be deleted on demand.
  await page.route(`**/api/v1/projects/*/qa-findings/${finding.id}`, async (route) => {
    const response = await route.fetch()
    const view = await response.json()
    await route.fulfill({
      response,
      json: {
        ...view,
        testRun: { ...view.testRun, available: false },
        artifacts: [{ ...view.artifacts[0], available: false }],
      },
    })
  })
  await page.goto(finding.path)

  await expect(details(page)).toContainText('This Test Run no longer exists.')
  await expect(details(page)).toContainText('run.logExpired, so it is no longer stored')
  await expect(details(page).getByRole('link', { name: 'stg' })).toHaveCount(1)
  await expect(details(page).getByRole('link')).toHaveCount(1)
})
