import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { createAccount, newAccount, roleAccounts } from './support/accounts'
import { createChatStage, createChatThread } from './support/chats'
import { expectScreen, livePreview } from './support/live-preview'
import { removeMember, shareProject } from './support/projects'
import { scriptRunner } from './support/runner'
import { createRunPreset, createScheduledRun } from './support/scheduled-runs'
import { launchControllableRun, takeControl } from './support/takeovers'
import { createTestRunStage } from './support/test-runs'
import { expect, test } from './support/test'

const red = '#ff0000'
/** A stream that the server ended is opened again after some seconds, and then refused. */
const noticed = { timeout: 15_000 }

function projectNavigation(page: Page) {
  return page.getByRole('navigation', { name: 'Project', exact: true })
}

function scheduleItem(page: Page, name: string) {
  return page.getByRole('list', { name: 'Scheduled Runs' }).getByRole('listitem', { name })
}

/** Collects what breaks on a page while it loses the Project. */
function recordCrashes(page: Page): Error[] {
  const crashes: Error[] = []
  page.on('pageerror', (error) => crashes.push(error))
  return crashes
}

async function expectMissingProject(page: Page) {
  await expect(page.getByText('This no longer exists')).toBeVisible(noticed)
  await expect(projectNavigation(page)).toHaveCount(0)
  await expect(page.getByRole('textbox')).toHaveCount(0)
}

/** Leaving asks nothing, although the page had something to lose. */
async function leaveMissingProject(page: Page) {
  await page.getByRole('main').getByRole('link', { name: 'Projects' }).click()
  await expect(page).toHaveURL(/\/projects$/)
}

test('a removal ends an open conversation, and another invitation brings it back', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = `Look at the cart ${randomUUID().slice(0, 8)}`
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: 'Off I go' }, { hang: 'until_cancelled' }],
  })
  await chat.sendPrompt(prompt)
  const member = await signIn('qa_engineer', chat.path)
  const crashes = recordCrashes(member)
  await expect(member.getByText('Off I go')).toBeVisible()
  await member.getByRole('textbox', { name: 'Prompt' }).fill('And then the checkout')
  const owner = await signIn('admin', `/projects/${chat.project.id}/members`)

  await owner.getByRole('button', { name: 'Actions for Quinn Engineer' }).click()
  await owner.getByRole('menuitem', { name: 'Remove from Project' }).click()
  await owner.getByRole('button', { name: 'Remove', exact: true }).click()

  await expectMissingProject(member)
  await expect(member.getByText(prompt)).toHaveCount(0)
  expect(crashes).toEqual([])

  await shareProject(adminApi, chat.project.id, roleAccounts.qa_engineer)
  await member.getByRole('button', { name: 'Try again' }).click()
  await expect(member.getByText('Off I go')).toBeVisible()
  await expect(member.getByText('This turn was cancelled')).toBeVisible()
  await expect(member.getByRole('textbox', { name: 'Prompt' })).toBeVisible()
  await expect(member.getByRole('link', { name: chat.thread.title })).toBeVisible()
})

test('a removal ends a live takeover, and the holder can leave at once', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const holder = await signIn('qa_engineer', live.run.path)
  const owner = await signIn('admin', live.run.path)
  const crashes = recordCrashes(holder)
  await expectScreen(livePreview(holder), red)
  await takeControl(holder)
  await expect(livePreview(owner)).toContainText('Quinn Engineer has control.')

  await removeMember(adminApi, live.project.id, roleAccounts.qa_engineer)

  await expectMissingProject(holder)
  await leaveMissingProject(holder)
  expect(crashes).toEqual([])
  await expect(owner.getByRole('main').getByText('Cancelled', { exact: true })).toBeVisible()
})

test('a removal takes away a form that is only refused when it is saved', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const member = await signIn('qa_engineer', `/projects/${stage.project.id}/qa-findings/new`)
  const crashes = recordCrashes(member)
  await member.getByLabel('Title').fill('The cart loses an item')
  await member.getByRole('combobox', { name: 'Severity' }).click()
  await member.getByRole('option').first().click()

  await removeMember(adminApi, stage.project.id, roleAccounts.qa_engineer)
  await member.getByRole('button', { name: 'Create QA Finding' }).click()

  await expectMissingProject(member)
  await leaveMissingProject(member)
  expect(crashes).toEqual([])
})

test('a removed administrator goes on reading the results of their own Test Run', async ({
  adminApi,
  apiAs,
  signIn,
  stack,
}) => {
  const account = await createAccount(adminApi, newAccount('Ada Administrator'), 'admin')
  const accountApi = await apiAs(account)
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: accountApi,
    members: [account],
  })
  const thread = await createChatThread(accountApi, live.environment, 'Cart review')
  const runPage = await signIn(account, live.run.path)
  const chatPage = await signIn(account, `/projects/${live.project.id}/chat/${thread.id}`)
  const crashes = [recordCrashes(runPage), recordCrashes(chatPage)]
  await expectScreen(livePreview(runPage), red)
  await takeControl(runPage)
  await expect(runPage.getByRole('link', { name: thread.title })).toBeVisible()
  await expect(chatPage.getByRole('textbox', { name: 'Prompt' })).toBeVisible()

  await removeMember(adminApi, live.project.id, account)

  for (const page of [runPage, chatPage]) {
    await expect(page.getByText('as an administrator outside it')).toBeVisible(noticed)
    await expect(page.getByRole('region', { name: 'Chat Threads' })).toHaveCount(0)
    await expect(projectNavigation(page).getByRole('link', { name: 'New chat' })).toHaveCount(0)
  }
  await expect(chatPage.getByText('You do not have access to this page')).toBeVisible()
  await expect(chatPage.getByRole('textbox')).toHaveCount(0)
  const results = runPage.getByRole('main')
  await expect(results.getByText('Cancelled', { exact: true })).toBeVisible()
  await expect(results.getByRole('list', { name: 'Tests' })).toContainText('signs in')
  await expect(results.getByRole('button', { name: /cancel|control|save|run again/i })).toHaveCount(
    0,
  )
  await expect(results.getByRole('link', { name: /run again/i })).toHaveCount(0)
  expect(crashes).toEqual([[], []])
})

test('a removal suspends schedules until somebody switches them on', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment)
  await createScheduledRun(engineerApi, preset, { name: 'Every night' })
  await createScheduledRun(engineerApi, preset, { name: 'Paused by hand', enabled: false })
  await removeMember(adminApi, stage.project.id, roleAccounts.qa_engineer)

  const owner = await signIn('admin', `${stage.path}/schedules`)
  const suspended = scheduleItem(owner, 'Every night')
  await expect(suspended).toContainText('Suspended')
  await expect(suspended).toContainText('Quinn Engineer was removed from the Project')
  await expect(suspended).toContainText('Switch it on to let it use your permission from then on')
  await expect(suspended.getByRole('switch')).not.toBeChecked()
  await expect(scheduleItem(owner, 'Paused by hand')).toContainText('None while it is switched off')
  await expect(scheduleItem(owner, 'Paused by hand')).not.toContainText('Suspended')

  await shareProject(adminApi, stage.project.id, roleAccounts.qa_engineer)
  const member = await signIn('qa_engineer', `${stage.path}/schedules`)
  const own = scheduleItem(member, 'Every night')
  await expect(own).toContainText('You were removed from the Project')
  await expect(own.getByRole('switch')).not.toBeChecked()
  const viewer = await signIn('viewer', `${stage.path}/schedules`)
  await expect(scheduleItem(viewer, 'Every night')).toContainText(
    'It stays off until somebody who may launch Test Runs switches it on',
  )

  await own.getByRole('switch').click()
  await expect(own.getByRole('switch')).toBeChecked()
  await expect(own).not.toContainText('Suspended')
  await own.getByRole('switch').click()
  await expect(own).toContainText('None while it is switched off')
  await expect(own).not.toContainText('Suspended')
})

test('removing and reinviting a Publisher never restores their report link', async ({
  adminApi,
  engineerApi,
  signIn,
  browser,
}) => {
  const { createProject } = await import('./support/projects')
  const { createQaFinding } = await import('./support/qa-findings')
  const project = await createProject(adminApi)
  const settings = await adminApi.patch(`/api/v1/projects/${project.id}`, {
    data: {
      sharingSettings: {
        enabled: true,
        qaEngineersMayPublish: true,
        defaultExpiryDays: 7,
        maxExpiryDays: 90,
      },
    },
  })
  expect(settings.status()).toBe(200)
  const finding = await createQaFinding(adminApi, project.id)
  const path = `/api/v1/projects/${project.id}/qa-findings/${finding.id}/publication-draft`
  const saved = await engineerApi.put(path, { data: { title: 'Member report' } })
  expect(saved.status()).toBe(200)
  const draft = await saved.json()
  const reviewed = await engineerApi.post(`${path}/review`, { data: { revision: draft.revision } })
  expect(reviewed.status()).toBe(200)
  const published = await engineerApi.post(`${path}/publish`, {
    data: { revision: draft.revision, expiryDays: 7 },
  })
  expect(published.status()).toBe(200)
  const link = await published.json()
  const recipient = await browser.newContext()
  const external = await recipient.newPage()
  await external.goto(link.url)
  await expect(external.getByText('Member report')).toBeVisible()
  const owner = await signIn('admin', `/projects/${project.id}/members`)
  await owner.getByRole('button', { name: 'Actions for Quinn Engineer' }).click()
  await owner.getByRole('menuitem', { name: 'Remove from Project' }).click()
  await owner.getByRole('button', { name: 'Remove', exact: true }).click()
  await external.reload()
  await expect(external.getByText('This report is unavailable')).toBeVisible()
  await owner.getByRole('button', { name: 'Invite member' }).click()
  const dialog = owner.getByRole('dialog', { name: 'Invite a member' })
  await dialog
    .getByRole('searchbox', { name: 'Name or email address' })
    .fill(roleAccounts.qa_engineer.email)
  await dialog.getByRole('button', { name: 'Invite Quinn Engineer' }).click()
  await expect(dialog.getByText('Nobody to invite')).toBeVisible()
  await dialog.getByRole('button', { name: 'Close' }).click()
  await external.reload()
  await expect(external.getByText('This report is unavailable')).toBeVisible()
  await expect(external.getByText('Member report')).toHaveCount(0)
  await recipient.close()
})
