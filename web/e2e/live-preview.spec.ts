import { randomUUID } from 'node:crypto'
import type { APIRequestContext } from '@playwright/test'
import { createAccount, newAccount } from './support/accounts'
import { createChatStage } from './support/chats'
import { expectScreen, livePreview } from './support/live-preview'
import { shareProject } from './support/projects'
import {
  forgetAgentBrowser,
  runnerRequests,
  screenInputs,
  scriptAgentBrowser,
  scriptRunner,
  signalRunner,
} from './support/runner'
import { expect, test } from './support/test'
import { createTestRunStage, testEnded, testStarted, testsFound } from './support/test-runs'

const red = '#ff0000'
const blue = '#0000ff'
const agentBrowser = "Agent's browser"

test.afterEach(({ stack }) => forgetAgentBrowser(stack.runnerDirectory))

/** Launches a run whose browser is red until the signal `painted` and then blue until `over`. */
async function launchWatchedRun(
  adminApi: APIRequestContext,
  runnerDirectory: string,
  launcherApi = adminApi,
) {
  const stage = await createTestRunStage(adminApi, runnerDirectory)
  const buying = { title: 'buys an item' }
  await stage.script([
    testsFound(1),
    testStarted(buying),
    { screen: { color: red } },
    stage.waitFor('painted'),
    { screen: { color: blue } },
    stage.waitFor('over'),
    testEnded(buying, 'passed'),
  ])
  return { ...stage, run: await stage.launch({ mode: 'ui_live' }, launcherApi) }
}

/**
 * Creates a Chat Thread with a long answer, whose agent opens a browser at the
 * signal `open` and closes it at `close`.
 */
async function createExploringChat(
  adminApi: APIRequestContext,
  creatorApi: APIRequestContext,
  runnerDirectory: string,
) {
  const chat = await createChatStage(adminApi, { creatorApi })
  const prompt = `Explore the shop ${randomUUID().slice(0, 8)}`
  const paragraphs = Array.from(
    { length: 40 },
    (_, index) => `Paragraph ${index + 1}. ${'The cart has some text. '.repeat(8)}`,
  )
  await scriptAgentBrowser(runnerDirectory, [
    { screen: { color: red } },
    { answer: { url: 'https://dev.acme.test/', title: 'Shop', snapshot: '- button "Buy"' } },
    { waitFor: `${prompt} painted` },
    { screen: { color: blue } },
  ])
  await scriptRunner(runnerDirectory, {
    match: prompt,
    turn: [
      { text: paragraphs.join('\n\n') },
      { waitFor: `${prompt} open` },
      { tool: { name: 'browser_explore', input: {} } },
      { waitFor: `${prompt} close` },
      { tool: { name: 'browser_explore', input: { close: true } } },
      { waitFor: `${prompt} over` },
    ],
  })
  return {
    ...chat,
    prompt,
    signal: (name: string) => signalRunner(runnerDirectory, `${prompt} ${name}`),
  }
}

test('shows the browser of a Test Run from its start to its end', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const buying = { title: 'buys an item' }
  await stage.script([
    testsFound(1),
    testStarted(buying),
    stage.waitFor('launched'),
    { screen: { color: red } },
    stage.waitFor('painted'),
    { screen: { color: blue, x: 100, y: 100, width: 50, height: 50 } },
    stage.waitFor('over'),
    testEnded(buying, 'passed'),
  ])
  const run = await stage.launch({ mode: 'ui_live' })
  const page = await signIn('viewer', run.path)
  const preview = livePreview(page)

  await expect(preview.getByRole('status', { name: 'State of the screen' })).toHaveText(
    'The browser is starting',
  )
  await stage.signal('launched')
  await expect(preview.getByText('Live', { exact: true })).toBeVisible()
  await expectScreen(preview, red, { x: 120, y: 120 })
  await stage.signal('painted')
  await expectScreen(preview, blue, { x: 120, y: 120 })
  await expectScreen(preview, red, { x: 90, y: 90 })

  await stage.signal('over')
  await expect(preview).toBeHidden()
  await expect(page.getByRole('main')).toContainText('Passed 1')
})

test('a second viewer and a page load join in the middle', async ({ adminApi, signIn, stack }) => {
  const watched = await launchWatchedRun(adminApi, stack.runnerDirectory)
  const viewer = await signIn('viewer', watched.run.path)
  await expectScreen(livePreview(viewer), red)

  const engineer = await signIn('qa_engineer', watched.run.path)
  await expectScreen(livePreview(engineer), red)
  await viewer.reload()
  await expectScreen(livePreview(viewer), red)
  await watched.signal('painted')
  for (const page of [viewer, engineer]) await expectScreen(livePreview(page), blue)

  await engineer.getByRole('link', { name: 'All Test Runs' }).click()
  await expect(livePreview(engineer)).toBeHidden()
  await expect(livePreview(viewer).getByText('Live', { exact: true })).toBeVisible()
  await watched.signal('over')
})

test('connects again with a new link, and keeps every link to itself', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const watched = await launchWatchedRun(adminApi, stack.runnerDirectory)
  const page = await signIn('viewer')
  const links: string[] = []
  const consoleTexts: string[] = []
  page.on('websocket', (socket) => links.push(socket.url()))
  page.on('console', (message) => consoleTexts.push(message.text()))
  await page.goto(watched.run.path)
  const preview = livePreview(page)
  await expectScreen(preview, red)

  stack.dashboard.cutWebSockets()
  await expect(preview.getByRole('status', { name: 'State of the screen' })).toHaveText(
    'The connection broke. Connecting again…',
  )
  await watched.signal('painted')
  await expectScreen(preview, blue)

  // /api/v1/signed/<token>/projects/...
  const tokens = links.map((link) => new URL(link).pathname.split('/')[4] ?? '')
  expect(new Set(tokens).size).toBe(2)
  const traces = [stack.controlPlane.logs(), page.url(), ...consoleTexts].join('\n')
  for (const token of tokens) {
    expect(token.length).toBeGreaterThan(20)
    expect(traces).not.toContain(token)
  }
  await watched.signal('over')
})

test('a cancelled run takes its browser away', async ({ adminApi, engineerApi, signIn, stack }) => {
  const watched = await launchWatchedRun(adminApi, stack.runnerDirectory, engineerApi)
  const page = await signIn('qa_engineer', watched.run.path)
  await expectScreen(livePreview(page), red)

  await page.getByRole('button', { name: 'Cancel Test Run' }).click()
  await expect(livePreview(page)).toBeHidden()
  await expect(page.getByRole('main')).toContainText('Cancelled')
})

test('says so when the user may no longer watch', async ({ adminApi, signIn, stack }) => {
  const watched = await launchWatchedRun(adminApi, stack.runnerDirectory)
  const account = await createAccount(adminApi, newAccount('Wanda Watcher'), 'viewer')
  await shareProject(adminApi, watched.run.projectId, account)
  const page = await signIn(account, watched.run.path)
  await expectScreen(livePreview(page), red)

  const found = await adminApi.get('/api/v1/users', { params: { search: account.email } })
  const [user] = (await found.json()).items
  const changed = await adminApi.patch(`/api/v1/users/${user.id}`, { data: { roleIds: [] } })
  expect(changed.ok(), await changed.text()).toBe(true)
  // The API looks every few seconds.
  await expect(page.getByText('Your role does not allow this.')).toBeVisible({ timeout: 15_000 })
  await expect(livePreview(page)).toHaveCount(0)
  await watched.signal('over')
})

test('keys and clicks of people who watch do nothing', async ({ adminApi, signIn, stack }) => {
  const watched = await launchWatchedRun(adminApi, stack.runnerDirectory)
  const page = await signIn('admin', watched.run.path)
  const preview = livePreview(page)
  await expectScreen(preview, red)
  const inputsBefore = await screenInputs(stack.runnerDirectory)

  await preview.getByRole('img', { name: 'Screen of the browser' }).click({ force: true })
  await page.keyboard.type('hello')
  await expect(preview.locator('canvas')).not.toBeFocused()
  // From the button before the screen, one Tab leads past it.
  await preview.getByRole('button', { name: 'Take control' }).focus()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('tab', { name: 'Tests' })).toBeFocused()

  await watched.signal('painted')
  await expectScreen(preview, blue)
  expect(await screenInputs(stack.runnerDirectory)).toEqual(inputsBefore)
  await watched.signal('over')
})

test('shows the same connection in full size', async ({ adminApi, signIn, stack }) => {
  const watched = await launchWatchedRun(adminApi, stack.runnerDirectory)
  const page = await signIn('viewer')
  let connections = 0
  page.on('websocket', () => (connections += 1))
  await page.goto(watched.run.path)
  const preview = livePreview(page)
  await expectScreen(preview, red)
  const small = await preview.locator('canvas').boundingBox()

  await preview.getByRole('button', { name: 'full size' }).click()
  const dialog = page.getByRole('dialog', { name: 'Live preview' })
  await watched.signal('painted')
  await expectScreen(dialog, blue)
  await expect
    .poll(async () => (await dialog.locator('canvas').boundingBox())?.width)
    .toBeGreaterThan(small?.width ?? Infinity)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expectScreen(preview, blue)
  await expect
    .poll(async () => (await preview.locator('canvas').boundingBox())?.width)
    .toBe(small?.width)
  expect(connections).toBe(1)

  await preview.getByRole('button', { name: 'full size' }).click()
  await expectScreen(dialog, blue)
  await watched.signal('over')
  await expect(dialog).toBeHidden()
  await page.getByRole('tab', { name: 'Output' }).click()
})

test('slow motion of a Test Run reaches the API', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', `${stage.path}/new`)
  await expect(page.getByRole('checkbox', { name: 'Slow motion' })).toBeHidden()

  await page.getByRole('radio', { name: /^Browser, visible/ }).check()
  await page.getByRole('checkbox', { name: 'Slow motion' }).check()
  await page.getByLabel('Tags').fill(stage.tag)
  await page.getByLabel('Tags').press('Enter')
  await page.getByRole('button', { name: 'Start Test Run' }).click()

  await expect(page.getByRole('complementary', { name: 'Details' })).toContainText(
    'Slow motion500 ms before each action',
  )
})

test('the browser of the agent opens beside the conversation and closes again', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createExploringChat(adminApi, engineerApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', chat.path)
  await page.setViewportSize({ width: 1280, height: 720 })
  await chat.sendPrompt(chat.prompt)
  const conversation = page.getByRole('region', { name: 'Conversation' })
  await expect(conversation.getByText('Paragraph 40.')).toBeVisible()
  const reading = conversation.getByText('Paragraph 20.')
  await reading.evaluate((element) => element.scrollIntoView({ block: 'center' }))
  const prompt = page.getByRole('textbox', { name: 'Prompt' })
  await prompt.pressSequentially('Then look at')
  const middleOf = async (text: typeof reading) => {
    const box = await text.boundingBox()
    return box ? box.y + box.height / 2 : Number.NaN
  }
  const readingAt = await middleOf(reading)
  const promptAt = await prompt.boundingBox()

  await chat.signal('open')
  const preview = livePreview(page, agentBrowser)
  await expectScreen(preview, red)
  const screen = await preview.boundingBox()
  const text = await conversation.boundingBox()
  expect(screen?.x).toBeGreaterThanOrEqual((text?.x ?? 0) + (text?.width ?? Infinity))
  expect(Math.abs((await middleOf(reading)) - readingAt)).toBeLessThan(5)
  expect((await prompt.boundingBox())?.y).toBe(promptAt?.y)
  await expect(prompt).toBeFocused()
  await page.keyboard.type(' the cart')
  await expect(prompt).toHaveValue('Then look at the cart')

  await page.reload()
  await expectScreen(preview, red)
  await chat.signal('painted')
  await expectScreen(preview, blue)
  await expect(prompt).toHaveValue('')
  await reading.evaluate((element) => element.scrollIntoView({ block: 'center' }))
  const readingAgainAt = await middleOf(reading)
  await chat.signal('close')
  await expect(preview).toBeHidden()
  expect(Math.abs((await middleOf(reading)) - readingAgainAt)).toBeLessThan(5)
  await expect(page.getByText('The agent is working', { exact: true })).toBeVisible()
  const history = page.getByRole('complementary', { name: 'Test Runs in this chat' })
  await expect(history.getByText('Browser exploration')).toBeVisible()
  await expect(history.getByRole('link', { name: 'Open run' })).toBeVisible()
  await expect(history.getByRole('link', { name: 'Agent transcript' })).toBeVisible({
    timeout: 10000,
  })
  await expect(history.getByText('Run again')).toHaveCount(0)
  await history.getByRole('button', { name: 'Close run history' }).click()
  await expect(history).toBeHidden()
  await chat.signal('over')
  await page.reload()
  await page.getByRole('button', { name: 'Test Runs', exact: true }).click()
  await expect(history.getByText('Browser exploration')).toBeVisible()
  await expect(history.getByRole('link', { name: 'View all' })).toHaveAttribute(
    'href',
    /test-runs\?thread=/,
  )
})

test('on a phone the conversation stays usable below the browser', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createExploringChat(adminApi, engineerApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', chat.path)
  await page.setViewportSize({ width: 390, height: 844 })
  await chat.sendPrompt(chat.prompt)
  const conversation = page.getByRole('region', { name: 'Conversation' })
  const latest = conversation.getByText('Paragraph 40.')
  await expect(latest).toBeInViewport()

  await chat.signal('open')
  const preview = livePreview(page, agentBrowser)
  await expectScreen(preview, red)
  await expect(latest).toBeInViewport()
  await expect(page.getByRole('button', { name: 'Latest' })).toBeHidden()
  const heightBeside = (await conversation.boundingBox())?.height ?? 0
  expect(heightBeside).toBeGreaterThan(250)

  await preview.getByRole('button', { name: 'Hide the browser' }).click()
  await expect(preview.locator('canvas')).toBeHidden()
  await expect
    .poll(async () => (await conversation.boundingBox())?.height)
    .toBeGreaterThan(heightBeside)
  await preview.getByRole('button', { name: 'Show' }).click()
  await expectScreen(preview, red)
  await chat.signal('painted')
  await chat.signal('close')
  await expect(preview).toBeHidden()
  await expect(page.getByText('Browser exploration')).toBeVisible()
  await chat.signal('over')
})

test('a prompt in slow motion slows the browser of the agent down', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createExploringChat(adminApi, engineerApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', chat.path)
  await page.getByRole('button', { name: /Prompt settings/ }).click()
  await page.getByRole('combobox', { name: 'Auth Profile' }).click()
  await page.getByRole('option', { name: chat.authProfile.name }).click()
  await page.getByRole('switch', { name: 'Slow motion' }).click()
  await page.getByRole('textbox', { name: 'Prompt' }).click()
  await page.getByRole('textbox', { name: 'Prompt' }).fill(chat.prompt)
  await page.getByRole('button', { name: 'Send' }).click()

  await expect(page.getByRole('list', { name: 'Used by this turn' })).toHaveCount(0)
  await chat.signal('open')
  await expectScreen(livePreview(page, agentBrowser), red)
  // The conversation got narrower and still follows its end.
  await expect(page.getByText('Paragraph 40.')).toBeInViewport()
  const [browser] = (await runnerRequests(stack.runnerDirectory, 'test --retries=0')).slice(-1)
  expect(Object.entries(browser?.env ?? {})).toContainEqual([expect.stringMatching(/SLOW/), '500'])
  await chat.signal('painted')
  await chat.signal('close')
  await chat.signal('over')
})
