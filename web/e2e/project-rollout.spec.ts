import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { createAccount, deactivateAccount, newAccount, roleAccounts } from './support/accounts'
import { createChatStage, setChatThreadCreator } from './support/chats'
import { changeDatabase } from './support/database'
import { createPrivateProject, shareProject } from './support/projects'
import { createRunPreset, createScheduledRun } from './support/scheduled-runs'
import { createTestRunStage } from './support/test-runs'
import { expect, test } from './support/test'

/**
 * What existing Projects look like once migration 00179 made them private. Its
 * own tests prove that it leaves them in the state that is set up here.
 */

function projectCard(page: Page, name: string) {
  return page
    .getByRole('list', { name: 'Projects' })
    .getByRole('listitem')
    .filter({ hasText: name })
}

function turn(page: Page, number: number) {
  return page.getByRole('article', { name: new RegExp(`^Turn ${number} by`) })
}

/** Nobody was invited yet when the Project became private. */
async function removeEveryMember(database: string, projectId: string) {
  await changeDatabase(database, `DELETE FROM project_members WHERE project_id = '${projectId}'`)
}

test('an administrator finds the Projects without a working owner and gives one to somebody', async ({
  adminApi,
  apiAs,
  signIn,
  stack,
}) => {
  const id = randomUUID().slice(0, 8)
  const formerOwner = await createAccount(adminApi, newAccount('Olga Offboarded'), 'qa_engineer')
  const newOwner = await createAccount(adminApi, newAccount('Rita Replacement'), 'qa_engineer')
  const formerOwnerApi = await apiAs(formerOwner)
  const unowned = await createPrivateProject(formerOwnerApi, { name: `Unowned ${id}` })
  const abandoned = await createPrivateProject(formerOwnerApi, { name: `Abandoned ${id}` })
  const cleared = await changeDatabase(
    stack.database,
    `UPDATE projects SET owner_id = NULL WHERE id = '${unowned.id}'`,
  )
  expect(cleared).toBe('UPDATE 1')
  await deactivateAccount(adminApi, formerOwner)
  const admin = await signIn('admin', `/projects?scope=all&search=${id}`)

  await expect(projectCard(admin, abandoned.name)).toContainText(
    'Owner: Olga Offboarded (account deactivated)',
  )
  await expect(projectCard(admin, unowned.name)).toContainText('No owner')
  await projectCard(admin, unowned.name).getByRole('link', { name: unowned.name }).click()
  await admin.getByRole('button', { name: 'Assign an owner' }).click()
  const picker = admin.getByRole('dialog', { name: 'Assign an owner' })
  await picker.getByRole('searchbox', { name: 'Name or email address' }).fill(newOwner.email)
  await picker.getByRole('button', { name: 'Choose Rita Replacement' }).click()
  const confirmation = admin.getByRole('dialog', { name: 'Give this Project to Rita Replacement?' })
  await confirmation.getByRole('button', { name: 'Assign' }).click()
  await expect(confirmation).toBeHidden()

  const owner = await signIn(newOwner, '/projects?scope=owned')
  await expect(projectCard(owner, unowned.name)).toBeVisible()
  for (const role of ['admin', 'qa_engineer', 'viewer'] as const) {
    const other = await signIn(role, `/projects?search=${id}`)
    await expect(other.getByText(`No Project matches “${id}”`)).toBeVisible()
  }
})

test('a schedule whose user had no access at rollout says so until it is switched on', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment)
  const schedule = await createScheduledRun(engineerApi, preset, { name: 'Every night' })
  await removeEveryMember(stack.database, stage.project.id)
  const suspended = await changeDatabase(
    stack.database,
    `UPDATE scheduled_runs SET enabled = false, suspended_reason = 'OWNER_WITHOUT_ACCESS',
     next_run_at = NULL WHERE id = '${schedule.id}'`,
  )
  expect(suspended).toBe('UPDATE 1')
  const page = await signIn('admin', `${stage.path}/schedules`)
  const item = page
    .getByRole('list', { name: 'Scheduled Runs' })
    .getByRole('listitem', { name: 'Every night' })
  await expect(item).toContainText(
    'Suspended: The Project became private, and the user the schedule acted for was not a member.',
  )
  await expect(item.getByRole('switch')).not.toBeChecked()

  await item.getByRole('switch').click()

  await expect(item.getByRole('switch')).toBeChecked()
  await expect(item).not.toContainText('Suspended')
  await expect(item).toContainText('Uses the permission ofAdministrator')
})

test('a creator who is invited again sees an old thread with everybody who wrote in it', async ({
  adminApi,
  apiAs,
  engineerApi,
  signIn,
  stack,
}) => {
  const teammate = await createAccount(adminApi, newAccount('Tono Teammate'), 'qa_engineer')
  const chat = await createChatStage(adminApi, {
    creatorApi: await apiAs(teammate),
    members: [teammate],
  })
  const id = randomUUID().slice(0, 8)
  const [teammatePrompt, creatorPrompt] = [`Look at the cart ${id}`, `Go on ${id}`]
  await chat.sendPrompt(teammatePrompt)
  await chat.waitUntilIdle()
  await setChatThreadCreator(chat.thread.id, roleAccounts.qa_engineer)
  await chat.sendPrompt(creatorPrompt, engineerApi)
  await chat.waitUntilIdle(engineerApi)
  await removeEveryMember(stack.database, chat.project.id)
  const creator = await signIn('qa_engineer', chat.path)
  await expect(creator.getByText('This no longer exists')).toBeVisible()
  await expect(creator.getByText(teammatePrompt)).toHaveCount(0)

  await shareProject(adminApi, chat.project.id, roleAccounts.qa_engineer)
  await creator.reload()

  await expect(turn(creator, 1)).toContainText('Tono Teammate')
  await expect(turn(creator, 1).getByText(`You said: ${teammatePrompt}`)).toBeVisible()
  await expect(turn(creator, 2)).toContainText('Quinn Engineer')
  await expect(turn(creator, 2).getByText(`You said: ${creatorPrompt}`)).toBeVisible()
  const inviter = await signIn('admin', chat.path)
  await expect(inviter.getByText('This Chat Thread no longer exists')).toBeVisible()
  await expect(inviter.getByText(chat.thread.title)).toHaveCount(0)
  await expect(inviter.getByText(teammatePrompt)).toHaveCount(0)
})
