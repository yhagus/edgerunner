import type { APIRequestContext, Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import type { Account } from './support/accounts'
import type { GitRemote } from './support/git-remote'
import { createPrivateProject, createSyncedRepository, shareProject } from './support/projects'
import { createQaAsset } from './support/qa-assets'
import { createQaFinding } from './support/qa-findings'
import { createRunPreset, createScheduledRun } from './support/scheduled-runs'
import { createSecret, createTargetEnvironment, mapBranch } from './support/target-environments'
import { expect, test } from './support/test'

const askOwner = 'Ask the Project Owner, Olive Owner,'

/** Creates the account that owns the Projects of a test. */
function createOwner(adminApi: APIRequestContext): Promise<Account> {
  return createAccount(adminApi, newAccount('Olive Owner'), 'qa_engineer')
}

/** Creates a private Project with one of everything that its members share. */
async function createSharedWork(ownerApi: APIRequestContext, remote: GitRemote) {
  const project = await createPrivateProject(ownerApi)
  const [repository, environment] = await Promise.all([
    createSyncedRepository(ownerApi, project.id, remote.url),
    createTargetEnvironment(ownerApi, project.id, { name: 'stg' }),
    createQaAsset(ownerApi, project.id, 'notes.md', 'Check the cart'),
    createQaFinding(ownerApi, project.id, { title: 'The total is wrong' }),
  ])
  const [preset] = await Promise.all([
    createRunPreset(ownerApi, environment, { name: 'Smoke' }),
    mapBranch(ownerApi, environment, repository.id, 'staging'),
    createSecret(ownerApi, environment, 'QA_PASSWORD'),
  ])
  await createScheduledRun(ownerApi, preset, { name: 'Nightly' })
  return { project, repository, environment, path: `/projects/${project.id}` }
}
type SharedWork = Awaited<ReturnType<typeof createSharedWork>>

/** Visits the infrastructure of the Project, which is there to read but not to change. */
async function expectReadOnlyInfrastructure(
  page: Page,
  { environment, path, repository }: SharedWork,
) {
  const main = page.getByRole('main')

  await page.goto(`${path}/tracked-repositories`)
  const repositories = page.getByRole('dialog', { name: 'Remote Repository' })
  await expect(repositories.getByRole('listitem', { name: repository.name })).toContainText(
    'Synced',
  )
  await expect(
    repositories.getByRole('button', { name: /^(Register|Sync|Actions for)/ }),
  ).toHaveCount(0)

  await page.goto(`${path}/environments`)
  await expect(main.getByRole('listitem', { name: 'stg' })).toBeVisible()
  await expect(main.getByRole('button')).toHaveCount(0)

  await page.goto(`${path}/environments/${environment.id}`)
  await expect(main.getByRole('listitem', { name: repository.name })).toContainText('staging')
  await expect(main.getByRole('row').filter({ hasText: 'QA_PASSWORD' })).toBeVisible()
  await expect(main.getByRole('button')).toHaveCount(0)
  await expect(main.getByText('Changes save automatically')).toHaveCount(0)
}

/** Visits what the members share. It is there to read, without any way to change or launch it. */
async function expectReadOnlyWork(page: Page, work: SharedWork) {
  const main = page.getByRole('main')

  await page.goto(`${work.path}/qa-assets?path=notes.md`)
  await expect(page.getByRole('textbox', { name: 'Source of notes.md' })).toContainText(
    'Check the cart',
  )
  await expect(main.getByRole('link', { name: /^(New file|Edit)$/ })).toHaveCount(0)

  await page.goto(`${work.path}/qa-findings`)
  await main.getByRole('link', { name: 'The total is wrong' }).click()
  await expect(page.getByRole('heading', { name: 'The total is wrong' })).toBeVisible()
  await expect(main.getByRole('link', { name: 'Edit' })).toHaveCount(0)
  await expect(main.getByRole('button', { name: 'Delete' })).toHaveCount(0)

  await page.goto(`${work.path}/test-runs/presets`)
  await page.getByRole('button', { name: 'Actions for Smoke' }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Show its Test Runs'])

  await page.goto(`${work.path}/test-runs/schedules`)
  await expect(page.getByRole('switch')).toBeDisabled()

  for (const form of ['test-runs/new', 'test-runs/presets/new', 'qa-findings/new']) {
    await page.goto(`${work.path}/${form}`)
    await expect(page.getByText('You do not have access to this page')).toBeVisible()
  }
}

test('the owner manages the Project and its infrastructure', async ({
  adminApi,
  apiAs,
  newGitRemote,
  signIn,
}) => {
  const owner = await createOwner(adminApi)
  const work = await createSharedWork(await apiAs(owner), await newGitRemote())
  const page = await signIn(owner, '/projects')

  await page.getByRole('button', { name: `Actions for ${work.project.name}` }).click()
  await expect(page.getByRole('menuitem', { name: 'Edit' })).toBeVisible()
  await expect(page.getByRole('menuitem', { name: 'Delete' })).toBeVisible()

  await page.goto(`${work.path}/tracked-repositories`)
  await expect(page.getByRole('button', { name: 'Register repository' })).toBeVisible()
  await expect(page.getByRole('button', { name: `Sync ${work.repository.name} now` })).toBeVisible()
  await page.getByRole('button', { name: `Actions for ${work.repository.name}` }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Edit', 'Delete'])

  await page.goto(`${work.path}/environments`)
  await expect(page.getByRole('button', { name: 'Create Target Environment' })).toBeVisible()
  await page.getByRole('button', { name: 'Actions for stg' }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Edit', 'Delete'])

  await page.goto(`${work.path}/environments/${work.environment.id}`)
  await expect(page.getByRole('button', { name: 'Edit', exact: true })).toBeVisible()
  await expect(
    page.getByRole('button', { name: `Branch of ${work.repository.name}` }),
  ).toBeVisible()
  for (const name of ['Add Environment Secret', 'Rotate QA_PASSWORD', 'Delete QA_PASSWORD']) {
    await expect(page.getByRole('button', { name })).toBeVisible()
  }
})

for (const { role, name } of [
  { role: 'qa_engineer', name: 'an invited engineer' },
  { role: 'admin', name: 'an invited administrator' },
]) {
  test(`${name} works on what is shared, but manages no infrastructure`, async ({
    adminApi,
    apiAs,
    newGitRemote,
    signIn,
  }) => {
    test.slow()
    const owner = await createOwner(adminApi)
    const member = await createAccount(adminApi, newAccount('Mia Member'), role)
    const ownerApi = await apiAs(owner)
    const work = await createSharedWork(ownerApi, await newGitRemote())
    await shareProject(ownerApi, work.project.id, member)
    const page = await signIn(member, '/projects')

    await expect(page.getByRole('link', { name: work.project.name })).toBeVisible()
    await expect(page.getByRole('button', { name: /^Actions for/ })).toHaveCount(0)
    await expectReadOnlyInfrastructure(page, work)

    await page.goto(`${work.path}/qa-assets?view=new`)
    await page.getByLabel('Path').fill('member.md')
    await page.getByRole('textbox', { name: 'Content of the new file' }).fill('From a member')
    await page.getByRole('button', { name: 'Create file' }).click()
    await expect(page.getByRole('textbox', { name: 'Source of member.md' })).toContainText(
      'From a member',
    )

    await page.goto(`${work.path}/qa-findings/new`)
    await page.getByLabel('Title').fill('Found by a member')
    await page.getByRole('combobox', { name: 'Severity' }).click()
    await page.getByRole('option', { name: 'High' }).click()
    await page.getByRole('button', { name: 'Create QA Finding' }).click()
    await expect(page.getByRole('heading', { name: 'Found by a member' })).toBeVisible()

    await page.goto(`${work.path}/test-runs/presets/new`)
    await page.getByLabel('Name').fill('Member preset')
    await page.getByRole('button', { name: 'Create Run Preset' }).click()
    await expect(page.getByRole('button', { name: 'Run Member preset' })).toBeVisible()

    await page.getByRole('link', { name: 'Scheduled Runs' }).click()
    await page.getByRole('switch').click()
    await expect(page.getByRole('listitem', { name: 'Nightly' })).toContainText(
      'None while it is switched off',
    )

    await page.goto(`${work.path}/chat`)
    await expect(page.getByRole('textbox', { name: 'Prompt' })).toBeVisible()
  })
}

test('an invited viewer reads what is shared and changes nothing', async ({
  adminApi,
  apiAs,
  newGitRemote,
  signIn,
}) => {
  test.slow()
  const owner = await createOwner(adminApi)
  const viewer = await createAccount(adminApi, newAccount('Rae Reader'), 'viewer')
  const ownerApi = await apiAs(owner)
  const work = await createSharedWork(ownerApi, await newGitRemote())
  await shareProject(ownerApi, work.project.id, viewer)

  const page = await signIn(viewer)

  await expectReadOnlyInfrastructure(page, work)
  await expectReadOnlyWork(page, work)
})

test('an administrator outside the Project reads what is shared and changes nothing', async ({
  adminApi,
  apiAs,
  newGitRemote,
  signIn,
}) => {
  test.slow()
  const owner = await createOwner(adminApi)
  const work = await createSharedWork(await apiAs(owner), await newGitRemote())

  const page = await signIn('admin')

  await expectReadOnlyInfrastructure(page, work)
  await expectReadOnlyWork(page, work)
})

test('a member of an empty Project learns to ask its owner for the infrastructure', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  test.slow()
  const owner = await createOwner(adminApi)
  const member = await createAccount(adminApi, newAccount('Mia Member'), 'qa_engineer')
  const ownerApi = await apiAs(owner)
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, member)
  const path = `/projects/${project.id}`
  const page = await signIn(member, `${path}/tracked-repositories`)
  const main = page.getByRole('main')

  await expect(page.getByRole('dialog', { name: 'Remote Repository' })).toContainText(
    `${askOwner} to register`,
  )
  await page.goto(`${path}/explorer`)
  await expect(main).toContainText(`${askOwner} to connect a Git repository`)

  for (const form of ['environments', 'test-runs/new', 'test-runs/presets/new']) {
    await page.goto(`${path}/${form}`)
    await expect(main).toContainText(`${askOwner} to add where this product is published`)
    await expect(main.getByRole('link', { name: 'Target Environments' })).toHaveCount(0)
  }

  await page.goto(`${path}/qa-findings/new`)
  await page.getByRole('button', { name: 'Add code' }).click()
  await expect(page.getByRole('dialog', { name: 'Add code' })).toContainText(
    `${askOwner} to register one`,
  )

  await page.goto(`${path}/chat`)
  const settings = page.getByRole('button', { name: 'Prompt settings: No environment' })
  await expect(settings).toBeVisible()
  await page.getByRole('textbox', { name: 'Prompt' }).fill('Look at the cart')
  await page.getByRole('textbox', { name: 'Prompt' }).press('Enter')
  await expect(page.getByText(`${askOwner} to add a Target Environment`)).toBeVisible()
  await settings.click()
  await expect(page.getByRole('dialog')).toContainText(`${askOwner} to add one`)
  await expect(page.getByRole('dialog').getByRole('link', { name: /environment/i })).toHaveCount(0)
  await page.keyboard.press('Escape')
  await page.getByRole('button', { name: 'New Chat Thread' }).click()
  await expect(page.getByRole('dialog', { name: 'New Chat Thread' })).toContainText(
    `${askOwner} to add one`,
  )
})

test('a member learns to ask the owner about broken infrastructure', async ({
  adminApi,
  apiAs,
  newGitRemote,
  signIn,
}) => {
  const owner = await createOwner(adminApi)
  const ownerApi = await apiAs(owner)
  const member = await createAccount(adminApi, newAccount('Mia Member'), 'qa_engineer')
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, member)
  const remote = await newGitRemote()
  const repository = await createSyncedRepository(ownerApi, project.id, remote.url)
  const environment = await createTargetEnvironment(ownerApi, project.id)
  await mapBranch(ownerApi, environment, repository.id, 'release/9')
  const data = { name: 'Typo', remoteUrl: 'file:///no/such/repository.git' }
  const path = `/projects/${project.id}`
  const created = await ownerApi.post(`/api/v1${path}/tracked-repositories`, { data })
  expect(created.status(), await created.text()).toBe(201)
  const { id: brokenId } = await created.json()

  const page = await signIn(member, `${path}/environments/${environment.id}`)
  const main = page.getByRole('main')
  await expect(main.getByRole('listitem', { name: repository.name })).toContainText(
    `${askOwner} to map another one`,
  )
  await expect(main.getByText('No Environment Secrets yet').locator('..')).toContainText(
    `${askOwner} to add`,
  )

  await page.goto(`${path}/tracked-repositories`)
  const broken = page.getByRole('dialog').getByRole('listitem', { name: 'Typo' })
  await expect(broken).toContainText('There is no repository at this address')
  await expect(broken).toContainText(`${askOwner} to look into it`)
  await expect(broken).not.toContainText('Check the remote URL')

  await page.goto(`${path}/explorer?repo=${brokenId}`)
  await expect(main.getByRole('status')).toContainText(`${askOwner} to look into it`)
})

test('an administrator outside a Project learns to ask its owner to join', async ({
  apiAs,
  adminApi,
  signIn,
}) => {
  const owner = await createOwner(adminApi)
  const project = await createPrivateProject(await apiAs(owner))

  const page = await signIn('admin', `/projects/${project.id}/qa-assets?view=new`)

  await expect(page.getByText(`${askOwner} to share it with you`)).toBeVisible()
})
