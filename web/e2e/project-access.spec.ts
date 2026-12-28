import type { Page } from '@playwright/test'
import { createAccount, newAccount, roleAccounts } from './support/accounts'
import { changeDatabase } from './support/database'
import { createChatThread } from './support/chats'
import { createPrivateProject, shareProject } from './support/projects'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

function projectCard(page: Page, name: string) {
  return page
    .getByRole('list', { name: 'Projects' })
    .getByRole('listitem')
    .filter({ hasText: name })
}

test('gives the owner of a Project every action in it', async ({ apiAs, signIn }) => {
  const project = await createPrivateProject(await apiAs(roleAccounts.qa_engineer))
  const page = await signIn('qa_engineer', '/projects')
  await expect(page.getByRole('button', { name: `Actions for ${project.name}` })).toBeVisible()

  await page.getByRole('link', { name: project.name, exact: true }).click()

  const navigation = page.getByRole('navigation', { name: 'Project', exact: true })
  await expect(navigation.getByRole('link', { name: 'New chat' })).toBeVisible()
  await navigation.getByRole('link', { name: 'Environments' }).click()
  await expect(page.getByRole('button', { name: /environment/i }).first()).toBeVisible()
  await expect(page.getByText('as an administrator')).toHaveCount(0)
})

test('hides a Project from somebody outside it, even when they know its address', async ({
  adminApi,
  signIn,
}) => {
  const project = await createPrivateProject(adminApi)
  const page = await signIn('qa_engineer', '/projects')
  await expect(page.getByRole('button', { name: 'Create Project' }).first()).toBeVisible()
  await expect(page.getByText('Loading Projects')).toHaveCount(0)
  await expect(page.getByText(project.name)).toHaveCount(0)

  for (const path of ['', '/test-runs', '/chat']) {
    await page.goto(`/projects/${project.id}${path}`)
    await expect(page.getByText('This no longer exists')).toBeVisible()
    await expect(page.getByText(project.name)).toHaveCount(0)
    await expect(page.getByRole('navigation', { name: 'Project', exact: true })).toHaveCount(0)
  }
})

test('lets an administrator outside a Project read all but its chats', async ({
  apiAs,
  signIn,
}) => {
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  const environment = await createTargetEnvironment(ownerApi, project.id, { name: 'staging' })
  const page = await signIn('admin', '/projects')
  await expect(page.getByText(project.name)).toHaveCount(0)

  await page.goto(`/projects/${project.id}`)

  await expect(page).toHaveURL(`/projects/${project.id}/test-runs`)
  await expect(page.getByText('as an administrator')).toContainText('Owner: Quinn Engineer')
  const navigation = page.getByRole('navigation', { name: 'Project', exact: true })
  await expect(navigation.getByRole('link')).toHaveText([
    'Test Runs',
    'QA Assets',
    'QA Findings',
    'Environments',
    'Members',
  ])
  await expect(page.getByRole('region', { name: 'Chat Threads' })).toHaveCount(0)
  await expect(page.getByText('No Test Runs yet')).toBeVisible()
  await expect(page.getByRole('main').getByRole('link', { name: /Test Run$/ })).toHaveCount(0)

  await navigation.getByRole('link', { name: 'QA Findings' }).click()
  await expect(page.getByText('No QA Findings yet')).toBeVisible()
  await expect(page.getByRole('link', { name: /new|create/i })).toHaveCount(0)

  await page.goto(`/projects/${project.id}/environments/${environment.id}`)
  await expect(page.getByRole('heading', { name: 'staging' })).toBeVisible()
  await expect(
    page.getByRole('main').getByRole('button', { name: /edit|add|delete/i }),
  ).toHaveCount(0)
})

test('refuses an administrator outside a Project its chats and forms', async ({
  apiAs,
  signIn,
}) => {
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  const environment = await createTargetEnvironment(ownerApi, project.id, { name: 'staging' })
  const thread = await createChatThread(ownerApi, environment, 'Cart review')
  const page = await signIn('admin')

  for (const path of ['chat', `chat/${thread.id}`, 'test-runs/new', 'qa-findings/new']) {
    await page.goto(`/projects/${project.id}/${path}`)
    await expect(page.getByText('You do not have access to this page')).toBeVisible()
    await expect(page.getByRole('main').getByRole('textbox')).toHaveCount(0)
  }
})

test('names the owner of a shared Project, and lets a member who is an administrator take part', async ({
  apiAs,
  signIn,
}) => {
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, roleAccounts.admin)
  const page = await signIn('admin', '/projects')

  const card = projectCard(page, project.name)
  await expect(card).toContainText('Owner: Quinn Engineer')
  await card.getByRole('link', { name: project.name }).click()

  await expect(page.getByRole('textbox', { name: 'Prompt' })).toBeVisible()
  await expect(page.getByText('as an administrator')).toHaveCount(0)
})

test('says when a Project has no owner', async ({ adminApi, apiAs, signIn, stack }) => {
  const account = await createAccount(adminApi, newAccount('Former Owner'), 'qa_engineer')
  const project = await createPrivateProject(await apiAs(account))
  await changeDatabase(
    stack.database,
    `UPDATE projects SET owner_id = NULL WHERE id = '${project.id}'`,
  )

  const page = await signIn('admin', `/projects/${project.id}`)

  await expect(page.getByText('as an administrator')).toContainText('No owner')
})
