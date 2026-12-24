import { randomUUID } from 'node:crypto'
import type { APIRequestContext } from '@playwright/test'
import { createChatStage } from './support/chats'
import { scriptRunner, signalRunner } from './support/runner'
import { launchControllableRun, saveAuthState } from './support/takeovers'
import { expect, test } from './support/test'
import { createTestRunStage, testsFound } from './support/test-runs'

// One runner for everything, so whatever comes second has to wait.
test.use({ serverSettings: { RUNNER_MAX_CONCURRENT: '1' } })

const waiting = /Waiting for a runner since \d{1,2}:\d{2}/

/** Afterwards the turn or Test Run at `path` has the only runner. */
async function waitUntilRunning(adminApi: APIRequestContext, path: string) {
  await expect.poll(async () => (await (await adminApi.get(path)).json()).status).toBe('running')
}

test('a prompt waits for the only runner, and then runs', async ({ adminApi, signIn, stack }) => {
  const busy = await createTestRunStage(adminApi, stack.runnerDirectory)
  await busy.script([testsFound(1), busy.waitFor('end')])
  const { id } = await busy.launch()
  await waitUntilRunning(adminApi, `/api/v1/projects/${busy.project.id}/test-runs/${id}`)
  const chat = await createChatStage(adminApi)
  const prompt = `Look at the cart ${randomUUID()}`
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: 'Here I go' }, { waitFor: prompt }],
  })
  const viewer = await signIn('viewer', chat.path)
  await expect(viewer.getByText('No prompt yet')).toBeVisible()

  await chat.sendPrompt(prompt)

  await expect(viewer.getByText(waiting)).toBeVisible()
  await expect(viewer.getByText('The prompt of Administrator is queued')).toBeVisible()
  await expect(viewer.getByRole('button', { name: 'Cancel turn' })).toHaveCount(0)
  const threadLink = viewer.getByRole('link', { name: 'Cart review' })
  await expect(threadLink).toContainText('Administrator is waiting')
  await viewer.reload()
  await expect(viewer.getByText(waiting)).toBeVisible()

  await busy.signal('end')
  await expect(viewer.getByText('The agent is working for Administrator')).toBeVisible()
  await expect(viewer.getByText('Here I go')).toBeVisible()
  await expect(threadLink).toContainText('Administrator is working')
  await expect(viewer.getByText(waiting)).toBeHidden()
  await signalRunner(stack.runnerDirectory, prompt)
  await chat.waitUntilIdle()
})

test('a prompt and a Test Run can be cancelled while they wait', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const busy = await createChatStage(adminApi)
  const prompt = `Take your time ${randomUUID()}`
  await scriptRunner(stack.runnerDirectory, { match: prompt, turn: [{ waitFor: prompt }] })
  const { id } = await busy.sendPrompt(prompt)
  await waitUntilRunning(adminApi, `${busy.apiPath}/turns/${id}`)
  const chat = await createChatStage(adminApi)
  const runs = await createTestRunStage(adminApi, stack.runnerDirectory)
  await chat.sendPrompt('Wait for your turn')
  const run = await runs.launch()
  const [chatPage, runPage] = await Promise.all([
    signIn('qa_engineer', chat.path),
    signIn('qa_engineer', run.path),
  ])

  const progress = runPage.getByRole('region', { name: 'Progress' })
  await expect(progress).toContainText(waiting)
  await runPage.reload()
  await expect(progress).toContainText(waiting)
  await runPage.getByRole('link', { name: 'All Test Runs' }).click()
  const row = runPage.getByRole('row').filter({ hasText: runs.tag })
  await expect(row).toContainText(waiting)
  await row.getByRole('link', { name: runs.tag }).click()
  await runPage.getByRole('button', { name: 'Cancel Test Run' }).click()
  await expect(runPage.getByText('Cancelled', { exact: true })).toBeVisible()
  await expect(progress).toBeHidden()

  await expect(chatPage.getByText(waiting)).toBeVisible()
  await chatPage.getByRole('button', { name: 'Cancel turn' }).click()
  await expect(chatPage.getByText('This turn was cancelled')).toBeVisible()
  await expect(chatPage.getByText('The agent had not started yet.')).toBeVisible()
  await expect(chatPage.getByText(waiting)).toBeHidden()

  await signalRunner(stack.runnerDirectory, prompt)
  await busy.waitUntilIdle()
})

test('a Test Run whose Browser Auth State is deleted while it waits says so', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory)
  const state = await saveAuthState(adminApi, live.run, 'Admin')
  const run = await live.launch({ authStateId: state.id })
  const page = await signIn('qa_engineer', run.path)
  await expect(page.getByRole('region', { name: 'Progress' })).toContainText(waiting)
  const states = `/api/v1/projects/${live.project.id}/target-environments/${live.environment.id}/auth-states`
  expect((await adminApi.delete(`${states}/${state.id}`)).ok()).toBe(true)
  await live.signal('acted')
  await live.signal('over')

  const reason = page.getByRole('region', { name: 'Why the Test Run did not pass' })
  await expect(reason).toContainText('The Browser Auth State was deleted before the run started.')
  await expect(reason).toContainText('It does not run signed out instead.')
  await page.getByRole('link', { name: 'Run again' }).click()
  await expect(page.getByText('Admin was deleted', { exact: true })).toBeVisible()
})
