import { randomUUID } from 'node:crypto'
import type { APIRequestContext, Page } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import type { Account } from './support/accounts'
import { createPrivateProject, shareProject } from './support/projects'
import { expect, test } from './support/test'

/** Matches what the page shows at once. */
const pageSize = 20

function projectNames(page: Page) {
  return page.getByRole('list', { name: 'Projects' }).getByRole('heading')
}

async function openScope(page: Page, scope: string) {
  const scopes = page.getByRole('navigation', { name: 'Project lists' })
  await scopes.getByRole('link', { name: scope }).click()
  await expect(scopes.getByRole('link', { name: scope })).toHaveAttribute('aria-current', 'page')
}

/** Creates Projects named `<prefix> 01` and so on, in the order of the list. */
async function createNumberedProjects(api: APIRequestContext, prefix: string, count: number) {
  const names = Array.from(
    { length: count },
    (_, index) => `${prefix} ${String(index + 1).padStart(2, '0')}`,
  )
  await Promise.all(names.map((name) => createPrivateProject(api, { name })))
  return names
}

/** Somebody with one own Project and one that a colleague shared, next to a third that is private. */
async function arrangeSharing(
  adminApi: APIRequestContext,
  apiAs: (account: Account) => Promise<APIRequestContext>,
  role: string,
) {
  const id = randomUUID().slice(0, 8)
  const account = await createAccount(adminApi, newAccount('Mira Member'), role)
  const colleague = await createAccount(adminApi, newAccount('Omar Owner'), 'qa_engineer')
  const colleagueApi = await apiAs(colleague)
  const own = await createPrivateProject(await apiAs(account), { name: `Own ${id}` })
  const shared = await createPrivateProject(colleagueApi, { name: `Shared ${id}` })
  const outside = await createPrivateProject(colleagueApi, { name: `Outside ${id}` })
  await shareProject(colleagueApi, shared.id, account)
  return { id, account, own, shared, outside }
}

test('lists own and shared Projects, together and apart', async ({ adminApi, apiAs, signIn }) => {
  const { account, own, shared } = await arrangeSharing(adminApi, apiAs, 'qa_engineer')
  const page = await signIn(account, '/projects')

  await expect(projectNames(page)).toHaveText([own.name, shared.name])
  const cards = page.getByRole('list', { name: 'Projects' }).getByRole('listitem')
  await expect(cards.filter({ hasText: shared.name })).toContainText('Owner: Omar Owner')
  await expect(cards.filter({ hasText: own.name })).not.toContainText('Owner:')
  await expect(page.getByRole('link', { name: 'All Projects' })).toHaveCount(0)

  await openScope(page, 'My Projects')
  await expect(projectNames(page)).toHaveText([own.name])
  await openScope(page, 'Shared with me')
  await expect(projectNames(page)).toHaveText([shared.name])
  await openScope(page, 'All accessible')
  await expect(projectNames(page)).toHaveText([own.name, shared.name])
})

test('keeps Projects of others out of the list of an administrator until they ask for all', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const { id, account, own, shared, outside } = await arrangeSharing(adminApi, apiAs, 'admin')
  const page = await signIn(account, '/projects')
  await expect(projectNames(page)).toHaveText([own.name, shared.name])

  await openScope(page, 'All Projects')
  await expect(page.getByRole('heading', { name: 'All Projects', level: 1 })).toBeVisible()
  await page.getByRole('searchbox', { name: 'Search Projects' }).fill(id)
  await expect(projectNames(page)).toHaveText([outside.name, own.name, shared.name])
  const card = page.getByRole('listitem').filter({ hasText: outside.name })
  await expect(card).toContainText('Owner: Omar Owner')
  await expect(card.getByRole('button', { name: /^Actions for/ })).toHaveCount(0)

  // The search stays when only the list changes.
  await openScope(page, 'All accessible')
  await expect(projectNames(page)).toHaveText([own.name, shared.name])
})

test('refuses the list of all Projects to anybody but administrators', async ({ signIn }) => {
  const page = await signIn('qa_engineer', '/projects?scope=all')

  await expect(page.getByText('You do not have access to this page')).toBeVisible()
  await page.getByRole('button', { name: 'Go to the start page' }).click()
  await expect(page).toHaveURL('/projects')
  await expect(page.getByRole('navigation', { name: 'Project lists' })).toBeVisible()
})

test('keeps the list, search and page through a reload and the way back', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Paula Pages'), 'qa_engineer')
  const names = await createNumberedProjects(await apiAs(account), 'Shop', pageSize + 1)
  await createPrivateProject(await apiAs(account), { name: 'Billing' })
  const page = await signIn(account, '/projects')
  await openScope(page, 'My Projects')
  await expect(page.getByText('22 Projects')).toBeVisible()
  await page.getByRole('searchbox', { name: 'Search Projects' }).fill('shop')
  await expect(page.getByText('21 Projects')).toBeVisible()
  await expect(projectNames(page)).toHaveText(names.slice(0, pageSize))

  await page.getByRole('link', { name: 'Page 2' }).click()
  const last = names.slice(pageSize)
  await expect(projectNames(page)).toHaveText(last)
  await page.reload()
  await expect(projectNames(page)).toHaveText(last)
  await expect(page.getByRole('searchbox', { name: 'Search Projects' })).toHaveValue('shop')

  await page.getByRole('link', { name: 'Shop 21' }).click()
  await expect(page.getByRole('heading', { name: 'Shop 21', level: 1 })).toBeVisible()
  await page.goBack()
  await expect(projectNames(page)).toHaveText(last)
  await expect(page.getByRole('link', { name: 'My Projects' })).toHaveAttribute(
    'aria-current',
    'page',
  )

  // A new search starts at its first page.
  await page.getByRole('searchbox', { name: 'Search Projects' }).fill('shop 0')
  await expect(projectNames(page)).toHaveText(names.slice(0, 9))
})

test('tells apart no Projects, none in a list and none found', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Nora New'), 'qa_engineer')
  const page = await signIn(account, '/projects')
  await expect(page.getByText('No Projects yet')).toBeVisible()

  const { name } = await createPrivateProject(await apiAs(account))
  await openScope(page, 'Shared with me')
  await expect(page.getByText('No Projects are shared with you')).toBeVisible()

  await openScope(page, 'My Projects')
  await expect(projectNames(page)).toHaveText([name])
  await page.getByRole('searchbox', { name: 'Search Projects' }).fill('nowhere')
  await expect(page.getByText('No Project matches “nowhere”')).toBeVisible()
  await page.getByRole('button', { name: 'Clear search' }).click()
  await expect(projectNames(page)).toHaveText([name])
})

test('shows the page before when the last Project of a page is deleted', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Dewi Deleting'), 'qa_engineer')
  const names = await createNumberedProjects(await apiAs(account), 'Shop', pageSize + 1)
  const page = await signIn(account, '/projects?page=2')
  await page.getByRole('button', { name: 'Actions for Shop 21' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  const confirmation = page.getByRole('dialog', { name: 'Delete Shop 21?' })
  await confirmation.getByRole('button', { name: 'Delete Project' }).click()

  await expect(confirmation).toBeHidden()
  await expect(projectNames(page)).toHaveText(names.slice(0, pageSize))
})

test('leads to a new Project that the shown page does not have', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Citra Creating'), 'qa_engineer')
  const names = await createNumberedProjects(await apiAs(account), 'Shop', pageSize)
  const page = await signIn(account, '/projects')
  await expect(projectNames(page)).toHaveText(names)
  await page.getByRole('button', { name: 'Create Project' }).click()
  const form = page.getByRole('dialog', { name: 'Create Project' })
  await form.getByLabel('Name', { exact: true }).fill('Warehouse')
  await form.getByLabel('Short name').fill(`warehouse-${randomUUID().slice(0, 8)}`)
  await form.getByRole('button', { name: 'Create' }).click()

  await expect(page.getByText('21 Projects')).toBeVisible()
  await page.getByRole('link', { name: 'Open Project' }).click()
  await expect(page.getByRole('heading', { name: 'Warehouse', level: 1 })).toBeVisible()
})
