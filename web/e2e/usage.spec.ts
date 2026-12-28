import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { changeRole, createAccount, newAccount, roleAccounts } from './support/accounts'
import { createChatStage, setChatThreadCreator } from './support/chats'
import { scriptRunner } from './support/runner'
import { expect, test } from './support/test'

function row(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name })
}

function totals(page: Page, term: string) {
  return page.getByRole('main').locator('dl > div').filter({ hasText: term }).first()
}

function turnOf(page: Page, number: number) {
  return page.getByRole('article', { name: `Turn ${number} by` })
}

/** What Claude Code reports at the end of a scripted turn. */
const longTurn = {
  usage: {
    input_tokens: 1200,
    output_tokens: 300,
    cache_creation_input_tokens: 50,
    cache_read_input_tokens: 4000,
  },
  total_cost_usd: 0.25,
}
const turnWithoutPrice = { modelUsage: { 'claude-sonnet': { costBasis: 'unknown' } } }

test('adds up turns and leads from a Project to its users and their Chat Threads', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi)
  const key = randomUUID()
  await scriptRunner(stack.runnerDirectory, {
    match: `long ${key}`,
    turn: [{ text: 'Done' }, { result: longTurn }],
  })
  await scriptRunner(stack.runnerDirectory, { match: `crash ${key}`, turn: [{ crash: true }] })
  await chat.sendPrompt(`long ${key}`)
  await chat.waitUntilIdle()
  await chat.sendPrompt(`crash ${key}`)
  await chat.waitUntilIdle()
  // Claude Code adds up the cost of the conversation, so this turn cost $0.01.
  await scriptRunner(stack.runnerDirectory, {
    match: `short ${key}`,
    turn: [{ text: 'Done' }, { result: { total_cost_usd: 0.26 } }],
  })
  await setChatThreadCreator(chat.thread.id, roleAccounts.qa_engineer)
  const { id } = await chat.sendPrompt(`short ${key}`, engineerApi)
  await expect
    .poll(async () => (await (await engineerApi.get(`${chat.apiPath}/turns/${id}`)).json()).status)
    .toBe('completed')

  const page = await signIn('qa_engineer')
  await page
    .getByRole('navigation', { name: 'Main' })
    .getByRole('link', { name: 'Chat Usage' })
    .click()
  await page.getByRole('button', { name: 'Project: All Projects' }).click()
  await page.getByRole('option', { name: chat.project.name }).click()
  await expect(page.getByRole('table').getByRole('link')).toHaveCount(1)
  await row(page, chat.project.name).getByRole('link').click()

  await expect(totals(page, 'Tokens')).toContainText('5,670')
  await expect(totals(page, 'Tokens')).toContainText('1,300 input')
  await expect(totals(page, 'Tokens')).toContainText('4,000 cache reads')
  await expect(totals(page, 'Tokens')).toContainText('1 turn without reported tokens')
  await expect(totals(page, 'Cost')).toContainText('$0.26')
  await expect(totals(page, 'Cost')).toContainText('1 turn with unknown cost not included')
  await expect(row(page, 'Administrator').getByRole('cell')).toContainText([
    'Administrator',
    /^2$/,
    '1,200',
    '300',
    '50',
    '4,000',
    /5,550.*\+ 1 turn not reported/,
    /\d m?s$/,
    /\$0\.25.*\+ 1 turn unknown/,
  ])
  await expect(row(page, 'Quinn Engineer')).toContainText('120')
  await expect(row(page, 'Quinn Engineer')).toContainText('$0.01')

  await row(page, 'Quinn Engineer').getByRole('link').click()
  await expect(page.getByRole('table').getByRole('link')).toHaveCount(1)
  await expect(row(page, 'Cart review')).toContainText(`in ${chat.project.name}`)
  await expect(row(page, 'Cart review')).toContainText('120')
  await page.reload()
  await expect(page.getByRole('radio', { name: 'Chat Thread' })).toBeChecked()
  await expect(page.getByRole('button', { name: 'User: Quinn Engineer' })).toBeVisible()
  await row(page, 'Cart review').getByRole('link').click()
  await expect(page).toHaveURL(chat.path)
  await page.goBack()
  await page.goBack()
  await expect(row(page, 'Administrator')).toBeVisible()
})

test('never shows an unknown cost as nothing', async ({ adminApi, signIn, stack }) => {
  const chat = await createChatStage(adminApi)
  const crash = `crash ${randomUUID()}`
  await scriptRunner(stack.runnerDirectory, { match: crash, turn: [{ crash: true }] })
  await chat.sendPrompt(crash)
  await chat.waitUntilIdle()

  const page = await signIn('admin', `/usage?project=${chat.project.id}`)

  await expect(totals(page, 'Cost')).toContainText('Unknown')
  await expect(row(page, chat.project.name)).toContainText('Unknown')
  await expect(page.getByRole('main')).not.toContainText('$0')
})

test('narrows the period down, also after a reload', async ({ adminApi, signIn }) => {
  const chat = await createChatStage(adminApi)
  await chat.sendPrompt('Look at the cart')
  await chat.waitUntilIdle()
  const page = await signIn('admin', `/usage?project=${chat.project.id}`)
  await expect(row(page, chat.project.name)).toBeVisible()

  await page.getByRole('combobox', { name: 'Period' }).click()
  await page.getByRole('option', { name: 'Own dates' }).click()
  await expect(row(page, chat.project.name)).toBeVisible()
  await page.getByLabel('First day').fill('2024-03-01')
  await expect(row(page, chat.project.name)).toBeVisible()
  await page.getByLabel('Last day').fill('2024-03-31')
  await expect(page.getByText('No turn ended in this period with these filters.')).toBeVisible()

  await page.reload()
  await expect(page.getByLabel('First day')).toHaveValue('2024-03-01')
  await expect(page.getByLabel('Last day')).toHaveValue('2024-03-31')
  await page.getByRole('link', { name: 'Show the usage of all time' }).click()
  await expect(page.getByRole('combobox', { name: 'Period' })).toContainText('All time')
  await expect(page.getByRole('table')).toBeVisible()
})

test('keeps the usage of what was deleted', async ({ adminApi, apiAs, signIn }) => {
  const account = await createAccount(adminApi, newAccount('Dana Deleted'), 'qa_engineer')
  const creatorApi = await apiAs(account)
  const chat = await createChatStage(adminApi, { creatorApi, members: [account] })
  await chat.sendPrompt('Look at the cart')
  await chat.waitUntilIdle()
  const found = await adminApi.get('/api/v1/users', { params: { search: account.email } })
  const { id: userId } = (await found.json()).items[0]
  const usagePath = `/usage?project=${chat.project.id}`
  const page = await signIn('admin', `${usagePath}&group=user`)
  await expect(row(page, 'Dana Deleted')).toContainText('120')

  const deletedThread = await creatorApi.delete(chat.apiPath)
  expect(deletedThread.status(), await deletedThread.text()).toBe(204)
  const deletedUser = await adminApi.delete(`/api/v1/users/${userId}`)
  expect(deletedUser.status(), await deletedUser.text()).toBe(204)

  await page.goto(`${usagePath}&group=user`)
  await expect(row(page, `Deleted user ${userId.slice(-8)}`)).toContainText('120')
  await page.goto(`${usagePath}&group=chat_thread`)
  const threadRow = row(page, 'Other Chat Threads')
  await expect(threadRow).toContainText('120')
  await expect(threadRow.getByRole('link')).toHaveCount(0)

  const deleted = await adminApi.delete(`/api/v1/projects/${chat.project.id}`)
  expect(deleted.status(), await deleted.text()).toBe(204)
  await page.goto(usagePath)
  await expect(row(page, `Deleted Project ${chat.project.id.slice(-8)}`)).toContainText('120')
})

test('keeps token counts and costs out of chat for all roles', async ({
  adminApi,
  apiAs,
  signIn,
  stack,
}) => {
  const account = await createAccount(adminApi, newAccount('Rina Reader'), 'qa_engineer')
  const chat = await createChatStage(adminApi, {
    creatorApi: await apiAs(account),
    members: [account],
  })
  const key = randomUUID()
  await scriptRunner(stack.runnerDirectory, {
    match: `list price ${key}`,
    turn: [{ text: 'Done' }, { result: longTurn }],
  })
  await scriptRunner(stack.runnerDirectory, {
    match: `no price ${key}`,
    turn: [{ text: 'Done' }, { result: turnWithoutPrice }],
  })
  await chat.sendPrompt(`list price ${key}`)
  await chat.waitUntilIdle()
  await chat.sendPrompt(`no price ${key}`)
  await chat.waitUntilIdle()

  for (const roleName of ['qa_engineer', 'viewer']) {
    await changeRole(adminApi, account, roleName)
    const page = await signIn(account, chat.path)
    for (const number of [1, 2]) {
      await expect(turnOf(page, number)).toContainText('Done')
      await expect(turnOf(page, number)).not.toContainText(/tokens read|written|Cost/)
    }
  }
})

test('is closed to viewers', async ({ signIn }) => {
  const page = await signIn('viewer')
  const navigation = page.getByRole('navigation', { name: 'Main' })
  await expect(navigation.getByRole('link', { name: 'Projects' })).toBeVisible()
  await expect(navigation.getByRole('link', { name: 'Chat Usage' })).toHaveCount(0)

  await page.goto('/usage')
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})
