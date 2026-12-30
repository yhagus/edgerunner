import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { roleAccounts } from './support/accounts'
import { createChatThread } from './support/chats'
import { holdRequests } from './support/held-requests'
import { createPrivateProject, createProject, projectCard, shareProject } from './support/projects'
import { expect, test } from './support/test'
import { createTestRunStage } from './support/test-runs'

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

test('creates a Project, opens it and changes it', async ({ signIn }) => {
  const id = randomUUID().slice(0, 8)
  const page = await signIn('qa_engineer', '/projects')
  await page.getByRole('button', { name: 'Create Project' }).first().click()
  const form = page.getByRole('dialog', { name: 'Create Project' })
  await form.getByLabel('Name', { exact: true }).fill(`Rights Engine ${id}`)
  await expect(form.getByLabel('Short name')).toHaveValue(`rights-engine-${id}`)
  await form.getByLabel('Description').fill('Licences and royalties')
  await form.getByRole('button', { name: 'Create' }).click()

  // The new card may already be in the unfiltered list. A pending search
  // replaces that list and closes any menu opened on the old card.
  const slug = `rights-engine-${id}`
  const search = page.waitForResponse((response) => {
    const url = new URL(response.url())
    return url.pathname === '/api/v1/projects' && url.searchParams.get('search') === slug
  })
  await page.getByRole('searchbox', { name: 'Search Projects' }).fill(slug)
  expect((await search).status()).toBe(200)
  const card = projectCard(page, slug)
  await expect(card).toContainText('Licences and royalties')

  await chooseAction(page, `Rights Engine ${id}`, 'Edit')
  const edit = page.getByRole('dialog', { name: `Edit Rights Engine ${id}` })
  await edit.getByLabel('Name', { exact: true }).fill(`Rights Portal ${id}`)
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()
  // Renaming keeps the short name.
  await expect(card).toContainText(`Rights Portal ${id}`)

  await card.getByRole('link', { name: `Rights Portal ${id}` }).click()
  await expect(page.getByRole('heading', { name: `Rights Portal ${id}`, level: 1 })).toBeVisible()
  const sidebar = page.getByRole('navigation', { name: 'Project' })
  await expect(sidebar.getByRole('link', { name: /Explorer|Tracked Repositories/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Explorer' })).toBeVisible()
})

test('Back returns to Projects and Forward reopens the project', async ({ adminApi, signIn }) => {
  const { name, slug } = await createProject(adminApi)
  const list = `/projects?search=${slug}`
  const page = await signIn('qa_engineer', list)
  const link = page.getByRole('link', { name, exact: true })
  await link.click()
  const heading = page.getByRole('heading', { name, exact: true, level: 1 })
  await expect(heading).toBeVisible()
  // The Project opens its first section a moment after its heading shows.
  await expect(page).toHaveURL(/\/chat$/)
  const section = page.url()

  await page.goBack()
  await expect(page).toHaveURL(list)
  await expect(link).toBeVisible()
  await page.goForward()
  await expect(page).toHaveURL(section)
  await expect(heading).toBeVisible()
})

test('explains that a short name is taken and keeps what was entered', async ({
  adminApi,
  signIn,
}) => {
  const { slug } = await createProject(adminApi)
  const page = await signIn('qa_engineer', '/projects')
  await page.getByRole('button', { name: 'Create Project' }).first().click()
  const form = page.getByRole('dialog', { name: 'Create Project' })
  await form.getByLabel('Name', { exact: true }).fill('Another one')
  await form.getByLabel('Short name').fill(slug)
  await form.getByRole('button', { name: 'Create' }).click()

  await expect(form.getByRole('alert')).toContainText('already has this short name')
  await expect(form.getByLabel('Name', { exact: true })).toHaveValue('Another one')
})

test('stays open until the answer is there, so that it cannot close another form', async ({
  apiAs,
  signIn,
}) => {
  const { id, name, slug } = await createPrivateProject(await apiAs(roleAccounts.qa_engineer))
  const page = await signIn('qa_engineer', `/projects?search=${slug}`)
  const saving = await holdRequests(page, 'PATCH', new RegExp(`/projects/${id}$`))
  await chooseAction(page, name, 'Edit')
  const form = page.getByRole('dialog', { name: `Edit ${name}` })
  await form.getByLabel('Description').fill('Licences')
  await form.getByRole('button', { name: 'Save' }).click()

  await expect(form.getByRole('button', { name: 'Cancel' })).toBeDisabled()
  await expect(form.getByRole('button', { name: 'Close' })).toBeDisabled()
  await page.keyboard.press('Escape')
  await expect(form).toBeVisible()
  saving.pass()
  await expect(form).toBeHidden()
  await expect(projectCard(page, name)).toContainText('Licences')
})

test('shows why a deletion failed, however long the answer took', async ({ apiAs, signIn }) => {
  const { id, name, slug } = await createPrivateProject(await apiAs(roleAccounts.qa_engineer))
  const page = await signIn('qa_engineer', `/projects?search=${slug}`)
  const deleting = await holdRequests(page, 'DELETE', new RegExp(`/projects/${id}$`))
  await chooseAction(page, name, 'Delete')
  const confirmation = page.getByRole('dialog', { name: `Delete ${name}?` })
  await confirmation.getByRole('button', { name: 'Delete Project' }).click()

  await expect(confirmation.getByRole('button', { name: 'Close' })).toBeDisabled()
  deleting.fail()
  await expect(confirmation.getByRole('alert')).toContainText('temporarily unavailable')
  await confirmation.getByRole('button', { name: 'Close' }).click()
  await expect(confirmation).toBeHidden()
})

test('warns the owner that the history of every member is lost, and keeps it on Cancel', async ({
  adminApi,
  apiAs,
  signIn,
  stack,
}) => {
  const { project, environment, launch } = await createTestRunStage(adminApi, stack.runnerDirectory)
  const { name, slug } = project
  const run = await launch()
  const memberApi = await apiAs(roleAccounts.qa_engineer)
  const thread = await createChatThread(memberApi, environment, 'Cart review')
  const member = await signIn('qa_engineer', `/projects/${project.id}/chat/${thread.id}`)
  await expect(member.getByRole('heading', { name: 'Cart review' })).toBeVisible()
  const owner = await signIn('admin', `/projects?search=${slug}`)

  await chooseAction(owner, name, 'Delete')
  const confirmation = owner.getByRole('dialog', { name: `Delete ${name}?` })
  await expect(confirmation).toContainText('permanently')
  await expect(confirmation).toContainText('Chat Threads and Test Runs of every member')
  await expect(confirmation).toContainText('results and Test Artifacts')
  await expect(confirmation).toContainText('QA Assets')
  await expect(confirmation).toContainText('Tracked Repositories')
  await expect(confirmation).toContainText('Target Environments')
  await expect(confirmation).toContainText('Environment Secrets')
  await confirmation.getByRole('button', { name: 'Cancel' }).click()

  await expect(confirmation).toBeHidden()
  await expect(projectCard(owner, name)).toBeVisible()
  await member.reload()
  await expect(member.getByRole('heading', { name: 'Cart review' })).toBeVisible()
  await owner.goto(run.path)
  await expect(owner.getByRole('tab', { name: 'Tests' })).toBeVisible()
})

test('deletes a Project for every member once the owner confirms', async ({ adminApi, signIn }) => {
  const { id, name, slug } = await createProject(adminApi)
  const owner = await signIn('admin', `/projects?search=${slug}`)
  const member = await signIn('qa_engineer', `/projects/${id}`)
  await expect(member.getByRole('heading', { name, level: 1 })).toBeVisible()

  await chooseAction(owner, name, 'Delete')
  const confirmation = owner.getByRole('dialog', { name: `Delete ${name}?` })
  await confirmation.getByRole('button', { name: 'Delete Project' }).click()

  await expect(confirmation).toBeHidden()
  await expect(owner.getByText(`No Project matches “${slug}”`)).toBeVisible()
  await owner.goto(`/projects/${id}`)
  await expect(owner.getByText('This no longer exists')).toBeVisible()
  await member.reload()
  await expect(member.getByText('This no longer exists')).toBeVisible()
})

test('refuses the deletion by somebody who no longer owns the Project', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const { id, name, slug } = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, id, roleAccounts.admin)
  const { id: userId } = await (await adminApi.get('/api/v1/auth/me')).json()
  const page = await signIn('qa_engineer', `/projects?search=${slug}`)
  await chooseAction(page, name, 'Delete')
  const transferred = await ownerApi.post(`/api/v1/projects/${id}/transfer`, { data: { userId } })
  expect(transferred.ok(), await transferred.text()).toBe(true)

  const confirmation = page.getByRole('dialog', { name: `Delete ${name}?` })
  await confirmation.getByRole('button', { name: 'Delete Project' }).click()

  await expect(confirmation.getByRole('alert')).toHaveText(
    'Only the Project Owner can delete this Project.',
  )
  await page.reload()
  await expect(projectCard(page, name)).toContainText('Owner: Administrator')
  await expect(page.getByRole('button', { name: `Actions for ${name}` })).toHaveCount(0)
})

test('lets a viewer look at Projects without changing them', async ({ adminApi, signIn }) => {
  const { name } = await createProject(adminApi)
  const page = await signIn('viewer')

  await page
    .getByRole('navigation', { name: 'Main' })
    .getByRole('link', { name: 'Projects' })
    .click()
  await page.getByRole('searchbox', { name: 'Search Projects' }).fill(name)
  await expect(projectCard(page, name)).toBeVisible()
  await expect(page.getByRole('button', { name: 'Create Project' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^Actions for/ })).toHaveCount(0)
})

test('keeps one sidebar across project sections and on mobile', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}`)
  const navigation = page.getByRole('navigation', { name: 'Project', exact: true })
  for (const [label, path] of [
    ['Test Runs', 'test-runs'],
    ['QA Assets', 'qa-assets'],
    ['QA Findings', 'qa-findings'],
    ['Target Environments', 'environments'],
    ['Project Members', 'members'],
    ['New chat', 'chat'],
  ] as const) {
    await navigation.getByRole('link', { name: label, exact: true }).click()
    await expect(page).toHaveURL(new URL(`/projects/${project.id}/${path}`, page.url()).href)
    await expect(navigation).toBeVisible()
    await expect(page.getByRole('navigation', { name: 'Main' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Hide sidebar' })).toBeVisible()
  }
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Open sidebar' }).click()
  await navigation.getByRole('link', { name: 'Test Runs' }).click()
  await expect(page.getByText('No Test Runs yet')).toBeVisible()
  await expect(navigation).toBeHidden()
  await page.getByRole('button', { name: 'Open sidebar' }).click()
  await navigation.getByRole('link', { name: 'New chat' }).click()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toBeVisible()
})
