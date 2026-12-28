import type { Page } from '@playwright/test'
import { createAccount, newAccount, roleAccounts } from './support/accounts'
import { createPrivateProject, shareProject } from './support/projects'
import { expect, test } from './support/test'

function memberRow(page: Page, name: string) {
  return page.getByRole('list', { name: 'Members' }).getByRole('listitem').filter({ hasText: name })
}

function inviteDialog(page: Page) {
  return page.getByRole('dialog', { name: 'Invite a member' })
}

function searchField(page: Page) {
  return inviteDialog(page).getByRole('searchbox', { name: 'Name or email address' })
}

async function searchPerson(page: Page, text: string) {
  await page.getByRole('button', { name: 'Invite member' }).click()
  await searchField(page).fill(text)
}

/** The page behind an open dialog is hidden from assistive technology, and so from `getByRole`. */
async function closeInviteDialog(page: Page) {
  await expect(inviteDialog(page).getByText('Nobody to invite')).toBeVisible()
  await inviteDialog(page).getByRole('button', { name: 'Close' }).click()
}

async function openRemoval(page: Page, name: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: 'Remove from Project' }).click()
  const confirmation = page.getByRole('dialog', { name: `Remove ${name}?` })
  await expect(confirmation).toBeVisible()
  return confirmation
}

test('lets the owner invite somebody, who then sees the Project', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Ingrid Invitee'), 'qa_engineer')
  const project = await createPrivateProject(await apiAs(roleAccounts.qa_engineer))
  const inviteePage = await signIn(account, '/projects')
  await expect(inviteePage.getByRole('button', { name: 'Create Project' }).first()).toBeVisible()
  await expect(inviteePage.getByText('Loading Projects')).toHaveCount(0)
  await expect(inviteePage.getByText(project.name)).toHaveCount(0)

  const page = await signIn('qa_engineer', `/projects/${project.id}`)
  const navigation = page.getByRole('navigation', { name: 'Project', exact: true })
  await navigation.getByRole('link', { name: 'Members' }).click()
  await expect(memberRow(page, 'Quinn Engineer')).toContainText('Owner')
  await searchPerson(page, account.email)
  await inviteDialog(page).getByRole('button', { name: 'Invite Ingrid Invitee' }).click()

  await closeInviteDialog(page)
  await expect(memberRow(page, 'Ingrid Invitee')).toContainText(account.email)

  await inviteePage.reload()
  await inviteePage.getByRole('link', { name: project.name, exact: true }).click()
  await expect(inviteePage.getByRole('heading', { name: project.name })).toBeVisible()
})

test('ends the access of a removed member until they are invited again', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Remy Removed'), 'qa_engineer')
  const ownerApi = await apiAs(roleAccounts.qa_engineer)
  const project = await createPrivateProject(ownerApi)
  await shareProject(ownerApi, project.id, account)
  const projectPath = `/projects/${project.id}`
  const memberPage = await signIn(account, `${projectPath}/test-runs`)
  await expect(memberPage.getByText('No Test Runs yet')).toBeVisible()

  const page = await signIn('qa_engineer', `${projectPath}/members`)
  await expect(memberRow(page, 'Remy Removed')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Actions for Quinn Engineer' })).toHaveCount(0)
  const confirmation = await openRemoval(page, 'Remy Removed')
  await expect(confirmation).toContainText('lose access to this Project at once')
  await expect(confirmation).toContainText('running chats and Test Runs stop')
  await expect(confirmation).toContainText(
    'Scheduled Runs are suspended until somebody enables them',
  )
  await expect(confirmation).toContainText('is kept')
  await expect(confirmation).toContainText('invite them again')
  await confirmation.getByRole('button', { name: 'Remove' }).click()
  await expect(confirmation).toBeHidden()
  await expect(memberRow(page, 'Remy Removed')).toHaveCount(0)

  await memberPage.goto(projectPath)
  await expect(memberPage.getByText('This no longer exists')).toBeVisible()
  await memberPage.goto('/projects')
  await expect(memberPage.getByRole('button', { name: 'Create Project' }).first()).toBeVisible()
  await expect(memberPage.getByText('Loading Projects')).toHaveCount(0)
  await expect(memberPage.getByText(project.name)).toHaveCount(0)

  await searchPerson(page, account.email)
  await inviteDialog(page).getByRole('button', { name: 'Invite Remy Removed' }).click()
  await closeInviteDialog(page)
  await expect(memberRow(page, 'Remy Removed')).toBeVisible()
  await memberPage.goto(projectPath)
  await expect(memberPage.getByRole('heading', { name: project.name })).toBeVisible()
})

test('explains changes that another tab of the owner made first', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  const account = await createAccount(adminApi, newAccount('Dita Duplicate'), 'viewer')
  const project = await createPrivateProject(await apiAs(roleAccounts.qa_engineer))
  const path = `/projects/${project.id}/members`
  const page = await signIn('qa_engineer', path)
  const otherTab = await page.context().newPage()
  await otherTab.goto(path)
  const invite = { name: 'Invite Dita Duplicate' }
  await searchPerson(page, account.email)
  await searchPerson(otherTab, account.email)
  await expect(inviteDialog(page).getByRole('button', invite)).toBeVisible()

  await inviteDialog(otherTab).getByRole('button', invite).click()
  await closeInviteDialog(otherTab)
  await expect(memberRow(otherTab, 'Dita Duplicate')).toBeVisible()
  await inviteDialog(page).getByRole('button', invite).click()

  await expect(inviteDialog(page).getByRole('alert')).toContainText(
    'Dita Duplicate is a member already',
  )
  await closeInviteDialog(page)
  await expect(memberRow(page, 'Dita Duplicate')).toHaveCount(1)

  const confirmation = await openRemoval(page, 'Dita Duplicate')
  const outdatedConfirmation = await openRemoval(otherTab, 'Dita Duplicate')
  await confirmation.getByRole('button', { name: 'Remove' }).click()
  await expect(memberRow(page, 'Dita Duplicate')).toHaveCount(0)
  await outdatedConfirmation.getByRole('button', { name: 'Remove' }).click()
  await expect(outdatedConfirmation.getByRole('alert')).toContainText(
    'They are not a member any more',
  )
  await outdatedConfirmation.getByRole('button', { name: 'Cancel' }).click()
  await expect(memberRow(otherTab, 'Dita Duplicate')).toHaveCount(0)
})

test('says when nobody to invite matches', async ({ apiAs, signIn }) => {
  const project = await createPrivateProject(await apiAs(roleAccounts.qa_engineer))
  const page = await signIn('qa_engineer', `/projects/${project.id}/members`)

  await searchPerson(page, 'q')
  await expect(inviteDialog(page).getByText('Type at least 2 characters')).toBeVisible()
  await searchField(page).fill(roleAccounts.qa_engineer.email)

  await expect(inviteDialog(page).getByText('Nobody to invite matches')).toBeVisible()
  await expect(inviteDialog(page).getByRole('button', { name: /^Invite/ })).toHaveCount(0)
})

for (const { reader, invited } of [
  { reader: 'qa_engineer', invited: true },
  { reader: 'viewer', invited: true },
  { reader: 'admin', invited: true },
  { reader: 'admin', invited: false },
] as const) {
  const relationship = invited ? 'an invited' : 'an outside'
  test(`shows ${relationship} ${reader} the members without actions or emails`, async ({
    adminApi,
    apiAs,
    signIn,
  }) => {
    const owner = await createAccount(adminApi, newAccount('Zoe Creator'), 'qa_engineer')
    const member = await createAccount(adminApi, newAccount('Abe Member'), 'viewer')
    const ownerApi = await apiAs(owner)
    const project = await createPrivateProject(ownerApi)
    const readers = invited ? [roleAccounts[reader]] : []
    await shareProject(ownerApi, project.id, member, ...readers)

    const page = await signIn(reader, `/projects/${project.id}/members`)

    const rows = page.getByRole('list', { name: 'Members' }).getByRole('listitem')
    await expect(rows).toHaveCount(2 + readers.length)
    await expect(rows.first()).toContainText('Zoe Creator')
    await expect(rows.first()).toContainText('Owner')
    await expect(memberRow(page, 'Abe Member')).toBeVisible()
    await expect(page.getByRole('main')).not.toContainText('@e2e.test')
    await expect(page.getByRole('main').getByRole('button')).toHaveCount(0)
  })
}
