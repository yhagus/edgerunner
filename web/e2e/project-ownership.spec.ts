import type { APIRequestContext, Page } from '@playwright/test'
import {
  changeRole,
  createAccount,
  deactivateAccount,
  deleteAccount,
  newAccount,
  reactivateAccount,
  roleAccounts,
} from './support/accounts'
import type { Account } from './support/accounts'
import { createChatThread } from './support/chats'
import { createPrivateProject, shareProject } from './support/projects'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

function memberRow(page: Page, name: string) {
  return page.getByRole('list', { name: 'Members' }).getByRole('listitem').filter({ hasText: name })
}

function recipients(page: Page) {
  return page.getByRole('list', { name: 'Possible owners' }).getByRole('listitem')
}

async function openTransfer(page: Page) {
  await page.getByRole('button', { name: 'Transfer ownership' }).click()
  const dialog = page.getByRole('dialog', { name: 'Transfer ownership' })
  await expect(dialog).toBeVisible()
  return dialog
}

test('transfers a Project to an eligible member and leaves the former owner a member', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const recipient = await createAccount(adminApi, newAccount('Nora Newowner'), 'qa_engineer')
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, recipient, roleAccounts.viewer)
  const environment = await createTargetEnvironment(ownerApi, project.id, { name: 'staging' })
  const thread = await createChatThread(ownerApi, environment, 'Cart review')
  const page = await signIn('qa_engineer', `/projects/${project.id}/members`)

  await openTransfer(page)
  await expect(recipients(page)).toHaveCount(1)
  await page.getByRole('button', { name: 'Choose Nora Newowner' }).click()
  const confirmation = page.getByRole('dialog', { name: 'Transfer this Project to Nora Newowner?' })
  await expect(confirmation).toContainText('alone control its settings, sharing and deletion')
  await expect(confirmation).toContainText('You stay a member')
  await expect(confirmation).toContainText('Chat Threads and Test Runs keep their owners')
  await confirmation.getByRole('button', { name: 'Transfer' }).click()

  await expect(confirmation).toBeHidden()
  await expect(memberRow(page, 'Nora Newowner')).toContainText('Owner')
  await expect(memberRow(page, 'Quinn Engineer')).not.toContainText('Owner')
  await expect(page.getByRole('main').getByRole('button')).toHaveCount(0)
  const navigation = page.getByRole('navigation', { name: 'Project', exact: true })
  await navigation.getByRole('link', { name: 'Environments' }).click()
  await page.getByRole('main').getByRole('link', { name: 'staging', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'staging' })).toBeVisible()
  await expect(
    page.getByRole('main').getByRole('button', { name: /edit|add|delete/i }),
  ).toHaveCount(0)
  await page.getByRole('link', { name: thread.title }).click()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toBeVisible()

  const recipientPage = await signIn(recipient, `/projects/${project.id}/members`)
  await expect(recipientPage.getByRole('button', { name: 'Transfer ownership' })).toBeVisible()
  await expect(recipientPage.getByRole('button', { name: 'Invite member' })).toBeVisible()
  await expect(recipientPage.getByText(thread.title)).toHaveCount(0)
})

test('explains that no member can own the Project while only a viewer takes part', async ({
  apiAs,
  signIn,
}) => {
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, roleAccounts.viewer)
  const page = await signIn('qa_engineer', `/projects/${project.id}/members`)

  const dialog = await openTransfer(page)

  await expect(dialog.getByText('No member can own this Project yet')).toBeVisible()
  await expect(dialog).toContainText('a role that allows creating, changing and deleting Projects')
  await dialog.getByRole('searchbox').fill('Vera')
  await expect(dialog.getByText('Nobody who can own this Project matches “Vera”')).toBeVisible()
  await expect(dialog.getByRole('button', { name: /^Choose/ })).toHaveCount(0)
})

test('explains that the chosen member can no longer own the Project', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const recipient = await createAccount(adminApi, newAccount('Dana Demoted'), 'qa_engineer')
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, recipient)
  const page = await signIn('qa_engineer', `/projects/${project.id}/members`)
  await openTransfer(page)
  await page.getByRole('button', { name: 'Choose Dana Demoted' }).click()
  const confirmation = page.getByRole('dialog', { name: 'Transfer this Project to Dana Demoted?' })
  await expect(confirmation).toBeVisible()
  await changeRole(adminApi, recipient, 'viewer')

  await confirmation.getByRole('button', { name: 'Transfer' }).click()

  await expect(confirmation.getByRole('alert')).toContainText('can no longer own this Project')
  await confirmation.getByRole('button', { name: 'Cancel' }).click()
  await expect(memberRow(page, 'Quinn Engineer')).toContainText('Owner')
  const dialog = await openTransfer(page)
  await expect(dialog.getByText('No member can own this Project yet')).toBeVisible()
})

test('explains that the Project was transferred in another tab, and shows its new owner', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const recipient = await createAccount(adminApi, newAccount('Tara Tabbed'), 'qa_engineer')
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, recipient)
  const page = await signIn('qa_engineer', `/projects/${project.id}/members`)
  await openTransfer(page)
  await page.getByRole('button', { name: 'Choose Tara Tabbed' }).click()
  const confirmation = page.getByRole('dialog', { name: 'Transfer this Project to Tara Tabbed?' })
  await expect(confirmation).toBeVisible()
  const [{ user }] = (
    await (await ownerApi.get(`/api/v1/projects/${project.id}/members`)).json()
  ).filter((member: { user: { name: string } }) => member.user.name === 'Tara Tabbed')
  const data = { userId: user.id }
  const transferred = await ownerApi.post(`/api/v1/projects/${project.id}/transfer`, { data })
  expect(transferred.ok(), await transferred.text()).toBe(true)

  await confirmation.getByRole('button', { name: 'Transfer' }).click()

  await expect(confirmation.getByRole('alert')).toContainText(
    'You do not own this Project any more',
  )
  await confirmation.getByRole('button', { name: 'Cancel' }).click()
  await expect(memberRow(page, 'Tara Tabbed')).toContainText('Owner')
  await expect(page.getByRole('main').getByRole('button')).toHaveCount(0)
})

/** Creates a Project that is shared with the QA engineer and the viewer of `roleAccounts`. */
async function createSharedProject(ownerApi: APIRequestContext) {
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, roleAccounts.qa_engineer, roleAccounts.viewer)
  return project
}

function ownershipNotice(page: Page) {
  return page.getByRole('region', { name: 'Ownership' })
}

async function chooseRecovery(page: Page, { name, email }: Account) {
  await ownershipNotice(page).getByRole('button', { name: 'Assign an owner' }).click()
  const dialog = page.getByRole('dialog', { name: 'Assign an owner' })
  await dialog.getByRole('searchbox', { name: 'Name or email address' }).fill(email)
  await dialog.getByRole('button', { name: `Choose ${name}` }).click()
  const confirmation = page.getByRole('dialog', { name: `Give this Project to ${name}?` })
  await expect(confirmation).toBeVisible()
  return confirmation
}

test('lets an administrator outside the Project replace an owner whose account is deactivated', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const owner = await createAccount(adminApi, newAccount('Olga Offboarded'), 'qa_engineer')
  const replacement = await createAccount(adminApi, newAccount('Rita Replacement'), 'qa_engineer')
  const project = await createSharedProject(await apiAs(owner))
  await deactivateAccount(adminApi, owner)
  const page = await signIn('admin', `/projects/${project.id}/members`)
  await expect(ownershipNotice(page)).toContainText('The account of its owner is deactivated')
  await expect(ownershipNotice(page)).toContainText('Olga Offboarded')

  const confirmation = await chooseRecovery(page, replacement)
  await expect(confirmation).toContainText('alone control its settings, sharing and deletion')
  await expect(confirmation).toContainText('Olga Offboarded stays a member')
  await expect(confirmation).toContainText('Chat Threads and Test Runs keep their owners')
  await confirmation.getByRole('button', { name: 'Assign' }).click()

  await expect(confirmation).toBeHidden()
  await expect(ownershipNotice(page)).toHaveCount(0)
  await expect(page.getByText('as an administrator')).toContainText('Owner: Rita Replacement')
  await expect(memberRow(page, 'Rita Replacement')).toContainText('Owner')
  await expect(memberRow(page, 'Olga Offboarded')).not.toContainText('Owner')
  const replacementPage = await signIn(replacement, `/projects/${project.id}/members`)
  await expect(replacementPage.getByRole('button', { name: 'Invite member' })).toBeVisible()
})

test('gives an administrator who takes over a Project without an owner full access at once', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const owner = await createAccount(adminApi, newAccount('Dora Deleted'), 'qa_engineer')
  const project = await createSharedProject(await apiAs(owner))
  await deleteAccount(adminApi, owner)
  const page = await signIn('admin', `/projects/${project.id}/members`)
  await expect(ownershipNotice(page)).toContainText('This Project has no owner')
  const navigation = page.getByRole('navigation', { name: 'Project', exact: true })
  await expect(navigation.getByRole('link', { name: 'Test Runs' })).toBeVisible()
  await expect(navigation.getByRole('link', { name: 'New chat' })).toHaveCount(0)

  const confirmation = await chooseRecovery(page, roleAccounts.admin)
  await confirmation.getByRole('button', { name: 'Assign' }).click()

  await expect(memberRow(page, 'Administrator')).toContainText('Owner')
  await expect(ownershipNotice(page)).toHaveCount(0)
  await expect(page.getByText('as an administrator')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Invite member' })).toBeVisible()
  await navigation.getByRole('link', { name: 'New chat' }).click()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toBeVisible()
})

test('explains that the Project got a working owner again before it was assigned', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const owner = await createAccount(adminApi, newAccount('Bea Back'), 'qa_engineer')
  const project = await createSharedProject(await apiAs(owner))
  await deactivateAccount(adminApi, owner)
  const page = await signIn('admin', `/projects/${project.id}/members`)
  const confirmation = await chooseRecovery(page, roleAccounts.qa_engineer)
  await reactivateAccount(adminApi, owner)

  await confirmation.getByRole('button', { name: 'Assign' }).click()

  await expect(confirmation.getByRole('alert')).toContainText('has a working owner')
  await confirmation.getByRole('button', { name: 'Cancel' }).click()
  await expect(ownershipNotice(page)).toHaveCount(0)
  await expect(memberRow(page, 'Bea Back')).toContainText('Owner')
})

test('tells members without an active owner whom to ask, and offers them no recovery', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const owner = await createAccount(adminApi, newAccount('Gina Gone'), 'qa_engineer')
  const project = await createSharedProject(await apiAs(owner))
  await deactivateAccount(adminApi, owner)

  for (const role of ['qa_engineer', 'viewer'] as const) {
    const page = await signIn(role, `/projects/${project.id}/members`)
    await expect(ownershipNotice(page)).toContainText('Gina Gone')
    await expect(ownershipNotice(page)).toContainText('Ask an administrator to assign a new owner')
    await expect(ownershipNotice(page).getByRole('button')).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Transfer ownership' })).toHaveCount(0)
  }
})

test('offers neither transfer nor recovery to others while the owner is active', async ({
  engineerApi,
  signIn,
}) => {
  const project = await createPrivateProject(engineerApi)
  await shareProject(engineerApi, project.id, roleAccounts.viewer)

  for (const role of ['admin', 'viewer'] as const) {
    const page = await signIn(role, `/projects/${project.id}/members`)
    await expect(memberRow(page, 'Quinn Engineer')).toContainText('Owner')
    await expect(page.getByRole('button', { name: 'Transfer ownership' })).toHaveCount(0)
    await expect(ownershipNotice(page)).toHaveCount(0)
  }
})
