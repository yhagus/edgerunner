import { randomUUID } from 'node:crypto'
import type { APIRequestContext, Page } from '@playwright/test'
import { changeRole, createAccount, newAccount, roleAccounts } from './support/accounts'
import { createChatStage, setChatThreadCreator } from './support/chats'
import { createEmptyGitRemote } from './support/git-remote'
import { createSyncedRepository } from './support/projects'
import { holdRequests } from './support/held-requests'
import { createQaAsset, updateQaAsset } from './support/qa-assets'
import { runnerRequests, scriptRunner, signalRunner } from './support/runner'
import { expect, test } from './support/test'

/** Text that no other test's script matches. It also names signals. */
function uniqueText(text: string): string {
  return `${text} ${randomUUID().slice(0, 8)}`
}

function turn(page: Page, number: number) {
  return page.getByRole('article', { name: new RegExp(`^Turn ${number} by`) })
}

/** The dashboard serves the other tests of its worker too. */
test.afterEach(({ stack }) => stack.dashboard.cutEventStreams({ refusals: 0 }))

/** The Auth Profiles of other tests are there too. */
async function chooseAuthProfile(page: Page, name: string) {
  await page.getByRole('button', { name: /Prompt settings/ }).click()
  await page.getByRole('combobox', { name: 'Auth Profile' }).click()
  await page.getByRole('option', { name }).click()
  await page.getByRole('textbox', { name: 'Prompt' }).click()
}

async function sendPrompt(page: Page, prompt: string) {
  await page.getByRole('textbox', { name: 'Prompt' }).fill(prompt)
  await page.getByRole('button', { name: 'Send' }).click()
}

test('every device of the creator shows the answer grow before the turn ends', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Look at the cart')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      { text: 'I will read ' },
      { waitFor: `${prompt} 1` },
      { text: 'the cart first.' },
      { tool: { name: 'Glob', input: { pattern: 'src/*.ts' }, output: 'src/cart.ts' } },
      { tool: { name: 'Read', input: { file_path: 'src/cart.ts' }, output: 'const items = []' } },
      { waitFor: `${prompt} 2` },
      { text: 'It has no limit.' },
    ],
  })
  const [laptop, phone] = await Promise.all([
    signIn('qa_engineer', chat.path),
    signIn('qa_engineer', chat.path),
  ])
  await expect(phone.getByText('No prompt yet')).toBeVisible()
  await chooseAuthProfile(laptop, chat.authProfile.name)
  await sendPrompt(laptop, prompt)

  for (const page of [laptop, phone]) {
    await expect(turn(page, 1)).toContainText('Quinn Engineer')
    await expect(turn(page, 1).getByText('I will read', { exact: true })).toBeVisible()
    await expect(page.getByText('The agent is working', { exact: true })).toBeVisible()
  }
  await signalRunner(stack.runnerDirectory, `${prompt} 1`)
  for (const page of [laptop, phone]) {
    await expect(turn(page, 1).getByText('the cart first.')).toBeVisible()
    const activity = turn(page, 1).getByRole('button', { name: '2 tool calls' })
    await expect(activity).toHaveAttribute('aria-expanded', 'false')
    await activity.click()
    await expect(turn(page, 1).getByRole('button', { name: 'Glob src/*.ts' })).toBeVisible()
    await turn(page, 1).getByRole('button', { name: 'Read src/cart.ts' }).click()
    await expect(turn(page, 1).getByText('const items = []')).toBeVisible()
    await expect(page.getByText('The agent is working', { exact: true })).toBeVisible()
  }
  await signalRunner(stack.runnerDirectory, `${prompt} 2`)
  for (const page of [laptop, phone]) {
    await expect(turn(page, 1).getByText('It has no limit.')).toBeVisible()
    await expect(turn(page, 1).getByText(/^\s*Took /)).toBeVisible()
    await expect(turn(page, 1).getByText(/tokens read/)).toHaveCount(0)
    await expect(page.getByText('The agent is working', { exact: true })).toBeHidden()
  }
})

test('an answer that starts before the prompt is confirmed stays', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Look at the cart')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: 'I will read ' }, { waitFor: `${prompt} 1` }, { text: 'the cart first.' }],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)
  stack.dashboard.delayAnswers(`${chat.apiPath}/turns`, 1500)
  await sendPrompt(page, prompt)

  await expect(turn(page, 1).getByText('I will read', { exact: true })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveValue('') // Confirmed.
  await expect(turn(page, 1).getByText('I will read', { exact: true })).toBeVisible()
  await signalRunner(stack.runnerDirectory, `${prompt} 1`)
  await expect(turn(page, 1).getByText('I will read the cart first.')).toBeVisible()
})

test('new text does not pull a reader back who has just scrolled up', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Look at the cart')
  const lines = Array.from({ length: 60 }, (_, index) => `Line ${index + 1}.`)
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      { text: lines.join('\n\n') },
      { waitFor: `${prompt} 1` },
      { text: '\n\nThe very end.' },
      { waitFor: `${prompt} 2` },
    ],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chat.sendPrompt(prompt)
  await expect(page.getByText('Line 60.')).toBeInViewport()

  // Browsers report a scroll only with the next frame. New text can be faster,
  // which this makes certain.
  await page.evaluate(() =>
    document.addEventListener('scroll', (event) => event.stopImmediatePropagation(), true),
  )
  await page.getByText('Line 20.').evaluate((element) => element.scrollIntoView())
  await signalRunner(stack.runnerDirectory, `${prompt} 1`)
  await expect(page.getByText('The very end.')).toBeAttached()
  await expect(page.getByText('Line 20.')).toBeInViewport()
  await expect(page.getByRole('button', { name: 'Latest' })).toBeVisible()
  await signalRunner(stack.runnerDirectory, `${prompt} 2`)
})

test('a reader who loses the connection misses and repeats nothing', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Count')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      { text: 'one' },
      { waitFor: `${prompt} 1` },
      { text: 'two' },
      { waitFor: `${prompt} 2` },
      { text: 'three' },
      { waitFor: `${prompt} 3` },
    ],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chat.sendPrompt(prompt)
  await expect(turn(page, 1).getByText('one')).toBeVisible()

  stack.dashboard.cutEventStreams({ refusals: 1 })
  await signalRunner(stack.runnerDirectory, `${prompt} 1`)
  // The browser waits two seconds before it connects again.
  await expect(turn(page, 1).getByText('two')).toBeVisible({ timeout: 10_000 })
  await signalRunner(stack.runnerDirectory, `${prompt} 2`)
  await expect(turn(page, 1).getByText('three')).toBeVisible()

  await expect(page.getByText('The agent is working', { exact: true })).toBeVisible()
  await expect(turn(page, 1).getByText(/^(one|two|three)$/)).toHaveText(['one', 'two', 'three'])
  await signalRunner(stack.runnerDirectory, `${prompt} 3`)
  await expect(turn(page, 1).getByText(/^\s*Took /)).toBeVisible()
  await expect(turn(page, 1).getByText(/^(one|two|three)$/)).toHaveText(['one', 'two', 'three'])
})

test('the creator goes on with an old thread of several users, using their own Auth Profile', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi)
  await chat.sendPrompt(uniqueText('Look at the cart'))
  await chat.waitUntilIdle()
  await setChatThreadCreator(chat.thread.id, roleAccounts.qa_engineer)
  const authToken = `sk-own-${randomUUID()}`
  const ownProfile = uniqueText('Own gateway')
  const created = await engineerApi.post('/api/v1/auth-profiles/personal', {
    data: {
      name: ownProfile,
      baseUrl: 'https://own.example.com',
      authToken,
      allowedModels: ['claude-sonnet', 'claude-opus'],
      defaultModel: 'claude-sonnet',
    },
  })
  expect(created.status(), await created.text()).toBe(201)

  const page = await signIn('qa_engineer', chat.path)
  await expect(turn(page, 1)).toContainText('Administrator')
  await chooseAuthProfile(page, ownProfile)
  await page.getByRole('combobox', { name: 'Model' }).click()
  await page.getByRole('option', { name: 'claude-opus' }).click()
  const prompt = uniqueText('Go on')
  await sendPrompt(page, prompt)

  await expect(turn(page, 2)).toContainText('Quinn Engineer')
  await expect(turn(page, 2)).not.toContainText('claude-opus')
  await expect(turn(page, 2).getByText(`You said: ${prompt}`)).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveValue('')
  const [request] = await runnerRequests(stack.runnerDirectory, prompt)
  expect(request?.env.ANTHROPIC_AUTH_TOKEN).toBe(authToken)
  expect(request?.args).toContain('--resume')

  // The next prompt starts with what this user sent last.
  await page.reload()
  await page.getByRole('button', { name: /Prompt settings/ }).click()
  await expect(page.getByRole('combobox', { name: 'Auth Profile' })).toContainText(ownProfile)
  await expect(page.getByRole('combobox', { name: 'Model' })).toContainText('claude-opus')
})

test('the creator goes on with an old thread of several users, using their own Agent Profile', async ({
  adminApi,
  apiAs,
  signIn,
  stack,
}) => {
  const [creator, formerTeammate] = await Promise.all(
    ['Citra Creator', 'Tono Teammate'].map((name) =>
      createAccount(adminApi, newAccount(name), 'qa_engineer'),
    ),
  )
  if (!creator || !formerTeammate) throw new Error('an account is missing')
  const creatorApi = await apiAs(creator)
  const teammateApi = await apiAs(formerTeammate)
  await teammateApi.patch('/api/v1/agent-profile', { data: { instructions: 'Answer in Dutch.' } })
  await creatorApi.patch('/api/v1/agent-profile', { data: { instructions: 'Answer in Thai.' } })
  const chat = await createChatStage(adminApi, {
    creatorApi: teammateApi,
    members: [creator, formerTeammate],
  })
  const [firstPrompt, nextPrompt] = [uniqueText('Look at the cart'), uniqueText('Go on')]
  await chat.sendPrompt(firstPrompt)
  await chat.waitUntilIdle()
  await setChatThreadCreator(chat.thread.id, creator)

  const page = await signIn(creator, chat.path)
  await expect(turn(page, 1)).toContainText('Tono Teammate')
  await chooseAuthProfile(page, chat.authProfile.name)
  await sendPrompt(page, nextPrompt)
  await expect(turn(page, 2)).toContainText('Citra Creator')
  await expect(turn(page, 2).getByText(`You said: ${nextPrompt}`)).toBeVisible()

  const [first] = await runnerRequests(stack.runnerDirectory, firstPrompt)
  const [next] = await runnerRequests(stack.runnerDirectory, nextPrompt)
  expect(JSON.stringify(first)).toContain('Answer in Dutch.')
  expect(next?.args).toContain('--resume')
  expect(JSON.stringify(next)).toContain('Answer in Thai.')
  expect(JSON.stringify(next)).not.toContain('Answer in Dutch.')
})

test('keeps a prompt that another device was faster with', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const busyPrompt = uniqueText('Take your time')
  await scriptRunner(stack.runnerDirectory, {
    match: busyPrompt,
    turn: [{ text: 'Working on it' }, { waitFor: busyPrompt }],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)
  // Two devices send at the same moment: this page does not know of the other turn yet.
  stack.dashboard.cutEventStreams({ refusals: Infinity })
  await chat.sendPrompt(busyPrompt)
  await sendPrompt(page, 'My own question')

  const alert = page.getByRole('alert').filter({ hasText: 'The agent is working' })
  await expect(alert).toBeVisible()
  await expect(alert).not.toContainText('Quinn Engineer')
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveValue('My own question')

  await expect(turn(page, 1)).toContainText(busyPrompt)
  await expect(page.getByRole('button', { name: 'Send' })).toBeDisabled()
  stack.dashboard.cutEventStreams({ refusals: 0 })
  await signalRunner(stack.runnerDirectory, busyPrompt)
  await expect(turn(page, 1).getByText(/^\s*Took /)).toBeVisible({ timeout: 15_000 })
  await page.getByRole('button', { name: 'Send' }).click()
  await expect(turn(page, 2).getByText('You said: My own question')).toBeVisible()
})

test('cancels a turn of another device, and what the agent did is kept', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Never end')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: 'Off I go' }, { hang: 'until_cancelled' }],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chat.sendPrompt(prompt)
  await expect(turn(page, 1).getByText('Off I go')).toBeVisible()

  await page.getByRole('button', { name: 'Cancel turn' }).click()

  await expect(turn(page, 1).getByText('This turn was cancelled')).toBeVisible()
  await expect(turn(page, 1).getByText('Off I go')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Cancel turn' })).toBeHidden()
})

test('says why a turn failed', async ({ adminApi, engineerApi, signIn, stack }) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Fall over')
  await scriptRunner(stack.runnerDirectory, { match: prompt, turn: [{ crash: true }] })
  const page = await signIn('qa_engineer', chat.path)
  await expect(page.getByText('No prompt yet')).toBeVisible()
  await chat.sendPrompt(prompt)

  const alert = turn(page, 1).getByRole('alert')
  await expect(alert).toContainText('This turn was interrupted')
  await expect(alert).toContainText('Send the prompt again')

  await expect(turn(page, 1)).toContainText('the agent will not remember it')

  // It is no news to who opens the Chat Thread later.
  await page.reload()
  await expect(turn(page, 1)).toContainText('This turn was interrupted')
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('retries the last failed prompt with its files only when the draft is empty', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)
  const prompt = uniqueText('Retry this file')
  await scriptRunner(stack.runnerDirectory, { match: prompt, turn: [{ crash: true }] })
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Attach files' }).click()
  await (
    await chooser
  ).setFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from('Original notes') })
  await expect(page.getByText('notes.txt')).toBeVisible()
  await sendPrompt(page, prompt)
  const retry = page.getByRole('button', { name: 'Retry', exact: true })
  await expect(retry).toBeEnabled()
  await page.reload()
  await expect(retry).toBeEnabled()
  const input = page.getByRole('textbox', { name: 'Prompt' })
  await input.fill('New question')
  await expect(retry).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Send' })).toBeEnabled()
  await input.clear()
  await retry.click()
  await expect(turn(page, 2)).toContainText(prompt)
  await expect(turn(page, 2)).toContainText('notes.txt')
  await expect
    .poll(async () => (await runnerRequests(stack.runnerDirectory, prompt)).length)
    .toBe(2)
  const requests = await runnerRequests(stack.runnerDirectory, prompt)
  expect(requests[1]?.stdin).toBe(requests[0]?.stdin)
})

test('stops asking for a Chat Thread that the user has left', async ({
  adminApi,
  engineerApi,
  signIn,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const thread = new RegExp(`/chat-threads/${chat.thread.id}$`)
  const page = await signIn('qa_engineer')
  await page.clock.install()
  // Makes the page load everything again, which fails when the user is gone.
  await page.route(/\/chat-threads\/[^/]+\/events/, (route) =>
    route.fulfill({ contentType: 'text/event-stream', body: 'event: reset\ndata: {}\n\n' }),
  )
  await page.goto(chat.path)
  await expect(page.getByText('No prompt yet')).toBeVisible()
  const loading = await holdRequests(page, 'GET', thread)
  await page.waitForRequest(thread)
  await page.getByRole('link', { name: 'Test Runs' }).click()
  await expect(page.getByText('No Test Runs yet')).toBeVisible()

  const requests: string[] = []
  page.on('request', (request) => {
    if (thread.test(request.url())) requests.push(request.url())
  })
  const answered = page.waitForResponse(thread)
  loading.fail()
  await answered
  await page.clock.runFor('01:00')
  // A round trip, after which any earlier request is known.
  await page.evaluate(() => fetch('/'))
  expect(requests).toEqual([])
})

test('attributes QA Assets that the agent wrote to the user and the thread', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Write a test')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ write: { path: 'tests/api/cart.spec.ts', content: 'export {}\n' } }, { text: 'Done' }],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)
  await sendPrompt(page, prompt)

  await turn(page, 1).getByText('The agent changed QA Assets in commit').getByRole('link').click()
  await expect(page).toHaveURL(/qa-assets\?view=commit/)
  await expect(page.getByText('tests/api/cart.spec.ts').first()).toBeVisible()
  await expect(page.getByText(/Quinn Engineer\s+in Chat Thread/)).toBeVisible()

  await page.getByRole('link', { name: /Chat Thread/ }).click()
  await expect(page.getByRole('heading', { name: 'Cart review' })).toBeVisible()
  await expect(turn(page, 1)).toBeVisible()
})

test('shows which files of the agent clashed or were left out', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const path = 'tests/api/price.spec.ts'
  await createQaAsset(adminApi, chat.project.id, path, 'export const price = 1\n')
  const prompt = uniqueText('Change the price')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      { write: { path, content: 'export const price = 2\n' } },
      { write: { path: 'fixtures/huge.txt', content: 'x'.repeat(5_300_000) } },
      { text: 'Written' },
      { waitFor: prompt },
    ],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chat.sendPrompt(prompt)
  await expect(turn(page, 1).getByText('Written')).toBeVisible()
  await updateQaAsset(adminApi, chat.project.id, path, 'export const price = 3\n')
  await signalRunner(stack.runnerDirectory, prompt)

  await expect(turn(page, 1).getByRole('list', { name: 'Files left out' })).toHaveText(
    'fixtures/huge.txt: too large',
  )
  const conflicts = turn(page, 1).getByRole('list', { name: 'Conflicts' })
  await expect(conflicts.getByRole('link', { name: path, exact: true })).toBeVisible()
  await conflicts.getByRole('link', { name: /^conflicts\// }).click()
  await expect(page.getByText('export const price = 2')).toBeVisible()
})

test('a citation opens the lines of the commit that the agent saw', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const remote = await createEmptyGitRemote(stack.storage)
  const lines = Array.from({ length: 300 }, (_, index) => `const line${index + 1} = 0\n`)
  const commit = await remote.commit('main', {
    'README.md': '# Shop\n',
    'src/__long__.ts': lines.join(''),
  })
  const { name } = await createSyncedRepository(adminApi, chat.project.id, remote.url)
  const prompt = uniqueText('Where is it?')
  const citation = `${name}/src/__long__.ts:200-201`
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: `The limit is in ${citation}, see also \`${name}/README.md:1\`.` }],
  })
  const page = await signIn('qa_engineer', chat.path)
  await chat.sendPrompt(prompt)

  await expect(turn(page, 1).getByRole('link', { name: `${name}/README.md:1` })).toBeVisible()
  await turn(page, 1).getByRole('link', { name: citation }).click()

  await expect(page).toHaveURL(new RegExp(`ref=${commit}&path=src/__long__.ts&line=200-201`))
  const code = page.getByRole('textbox', { name: 'Source of src/__long__.ts' })
  await expect(code.getByText('const line200 = 0')).toBeInViewport()
  await expect(code.locator('[aria-current="location"]')).toHaveText([
    'const line200 = 0',
    'const line201 = 0',
  ])
})

/** Creates a thread in a Project with one repository, which has a branch and an older commit. */
async function createStageWithBranches(
  adminApi: APIRequestContext,
  creatorApi: APIRequestContext,
  storage: string,
) {
  const chat = await createChatStage(adminApi, { creatorApi })
  const remote = await createEmptyGitRemote(storage)
  const olderCommit = await remote.commit('main', { 'src/old.ts': 'export {}\n' })
  await remote.commit('main', { 'src/new.ts': 'export {}\n' })
  await remote.commit('feature/login', { 'src/login.ts': 'export {}\n' })
  const { name } = await createSyncedRepository(adminApi, chat.project.id, remote.url)
  return { chat, olderCommit, repositoryName: name }
}

function branchPicker(page: Page, repositoryName: string) {
  return page.getByRole('button', { name: `Branch of ${repositoryName}` })
}

test('uses a different default branch for each repository in the selected environment', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi)
  const defaults = []
  for (const branch of ['develop', 'dev']) {
    const remote = await createEmptyGitRemote(stack.storage)
    await remote.commit('main', { 'README.md': 'main' })
    const commit = await remote.commit(branch, { 'README.md': branch })
    const repository = await createSyncedRepository(adminApi, chat.project.id, remote.url)
    defaults.push({ branch, commit, name: repository.name })
  }

  const page = await signIn('admin', chat.path)
  await page.getByRole('button', { name: /Prompt settings/ }).click()
  await page.getByRole('button', { name: 'Branches' }).click()
  const opened = page.waitForEvent('popup')
  await page.getByRole('link', { name: 'Edit environment defaults' }).click()
  const settings = await opened
  await expect(settings).toHaveURL(new RegExp(`/environments/${chat.environment.id}$`))
  for (const { branch, name } of defaults) {
    await branchPicker(settings, name).click()
    await settings.getByRole('option', { name: branch, exact: true }).click()
    await expect(branchPicker(settings, name)).toContainText(branch)
  }

  await chat.sendPrompt('Read both repositories')
  await chat.waitUntilIdle()
  const history = await adminApi.get(`${chat.apiPath}/turns`)
  const { repositories } = (await history.json()).items[0]
  for (const { branch, commit } of defaults) {
    expect(repositories).toContainEqual(expect.objectContaining({ ref: branch, commit }))
  }
})

test('overrides a branch for one thread', async ({ adminApi, engineerApi, signIn, stack }) => {
  const { chat, repositoryName } = await createStageWithBranches(
    adminApi,
    engineerApi,
    stack.storage,
  )
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)

  await page.getByRole('button', { name: /Prompt settings/ }).click()
  await page.getByRole('button', { name: 'Branches' }).click()
  await expect(branchPicker(page, repositoryName)).toContainText('main')
  await branchPicker(page, repositoryName).click()
  await page.getByRole('option', { name: 'feature/login' }).click()
  await page.getByRole('button', { name: 'Done' }).click()
  await sendPrompt(page, 'Read the login')
  await expect(turn(page, 1)).toContainText('Read the login')
  await expect(turn(page, 1)).not.toContainText('feature/login')

  // The thread keeps it, for other devices too.
  const phone = await signIn('qa_engineer', chat.path)
  await phone.getByRole('button', { name: /Prompt settings/ }).click()
  await phone.getByRole('button', { name: '1 override' }).click()
  await expect(branchPicker(phone, repositoryName)).toContainText('feature/login')
})

test('lets the agent read an older commit', async ({ adminApi, engineerApi, signIn, stack }) => {
  const { chat, olderCommit, repositoryName } = await createStageWithBranches(
    adminApi,
    engineerApi,
    stack.storage,
  )
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)

  await page.getByRole('button', { name: /Prompt settings/ }).click()
  await page.getByRole('button', { name: 'Branches' }).click()
  await branchPicker(page, repositoryName).click()
  await page.getByPlaceholder('Find a branch or tag, or paste a commit').fill(olderCommit)
  await page.getByRole('option', { name: `Use commit ${olderCommit.slice(0, 8)}` }).click()
  await page.getByRole('button', { name: 'Done' }).click()
  await sendPrompt(page, 'Read the older code')

  await expect(turn(page, 1).getByText(/^\s*Took /)).toBeVisible()
  const history = await engineerApi.get(`${chat.apiPath}/turns`)
  expect((await history.json()).items[0].repositories[0].commit).toBe(olderCommit)
})

test('names the repositories whose code the agent cannot read', async ({
  adminApi,
  engineerApi,
  signIn,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const data = { name: 'Backend', remoteUrl: 'file:///no/such/repository.git' }
  const created = await adminApi.post(`/api/v1/projects/${chat.project.id}/tracked-repositories`, {
    data,
  })
  expect(created.status(), await created.text()).toBe(201)
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)
  await sendPrompt(page, 'Read the backend')

  await expect(page.getByRole('alert').filter({ hasText: 'cannot read' })).toContainText(
    'Backend: Not synced yet',
  )
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveValue('Read the backend')
})

test('sends the first prompt from the project chat with history hidden', async ({
  adminApi,
  engineerApi,
  signIn,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const page = await signIn('qa_engineer', `/projects/${chat.project.id}/chat`)
  await page.getByRole('button', { name: 'Hide sidebar' }).click()
  await expect(page.getByRole('navigation', { name: 'Chat Threads' })).toBeHidden()
  await chooseAuthProfile(page, chat.authProfile.name)
  const prompt = uniqueText('Review the login')
  await sendPrompt(page, prompt)
  await expect(turn(page, 1)).toContainText(prompt)
  await page.getByRole('button', { name: 'Show sidebar' }).click()
  await expect(page.getByRole('link', { name: prompt })).toBeVisible()
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Open sidebar' }).click()
  await page.getByRole('link', { name: 'New chat', exact: true }).click()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveValue('')
})

test('retries a rejected first prompt in the same thread with its settings', async ({
  adminApi,
  engineerApi,
  signIn,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const page = await signIn('qa_engineer', `/projects/${chat.project.id}/chat`)
  await chooseAuthProfile(page, chat.authProfile.name)
  await page.getByRole('combobox', { name: 'Model' }).click()
  await page.getByRole('option', { name: 'claude-haiku' }).click()
  await page.route(
    '**/chat-threads/*/turns',
    (route) =>
      route.fulfill({
        status: 400,
        json: {
          statusCode: 400,
          errorCode: 'AUTH_PROFILE_MODEL_NOT_ALLOWED',
          message: 'Model unavailable',
        },
      }),
    { times: 1 },
  )
  const prompt = uniqueText('Check login')
  await sendPrompt(page, prompt)
  await expect(page.getByRole('alert').filter({ hasText: 'no longer offers' })).toBeVisible()
  const url = page.url()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveValue(prompt)
  await expect(page.getByRole('combobox', { name: 'Model' })).toContainText('claude-haiku')
  await page.getByRole('button', { name: 'Send' }).click()
  await expect(turn(page, 1)).toContainText(prompt)
  await expect(page).toHaveURL(url)
})

test('starts, renames and deletes a thread', async ({ adminApi, engineerApi, signIn }) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const page = await signIn('qa_engineer', `/projects/${chat.project.id}`)
  const threads = page.getByRole('navigation', { name: 'Chat Threads' })
  await expect(threads.getByRole('link', { name: 'Cart review' })).toBeVisible()

  await page.getByRole('button', { name: 'New Chat Thread' }).click()
  const form = page.getByRole('dialog', { name: 'New Chat Thread' })
  await expect(form.getByRole('combobox', { name: 'Target Environment' })).toContainText('dev')
  await form.getByRole('button', { name: 'Create' }).click()
  await chooseAuthProfile(page, chat.authProfile.name)
  await sendPrompt(page, 'Which risks has the login?')
  // The first prompt names the thread.
  await expect(threads.getByRole('link', { name: 'Which risks has the login?' })).toBeVisible()
  await expect(turn(page, 1).getByText(/^\s*Took /)).toBeVisible()

  const phone = await signIn('qa_engineer', new URL(page.url()).pathname)
  await expect(turn(phone, 1)).toBeVisible()
  await page.getByRole('button', { name: 'Actions for this Chat Thread' }).click()
  await page.getByRole('menuitem', { name: 'Rename' }).click()
  const rename = page.getByRole('dialog', { name: 'Rename Chat Thread' })
  await rename.getByLabel('Title').fill('Login risks')
  await rename.getByRole('button', { name: 'Save' }).click()
  await expect(threads.getByRole('link', { name: 'Login risks' })).toBeVisible()
  await expect(phone.getByRole('heading', { name: 'Login risks' })).toBeVisible()

  await page.getByRole('button', { name: 'Actions for this Chat Thread' }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('button', { name: 'Delete Chat Thread' }).click()
  await expect(threads.getByRole('link', { name: 'Login risks' })).toHaveCount(0)
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toBeVisible()
  await expect(phone.getByText('This Chat Thread no longer exists')).toBeVisible()
})

test('a creator whose role no longer allows prompts reads and watches only', async ({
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
  const prompt = uniqueText('Look around')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: 'Looking' }, { waitFor: prompt }],
  })
  await chat.sendPrompt(prompt)
  const engineer = await signIn(account, chat.path)
  await expect(turn(engineer, 1).getByText('Looking')).toBeVisible()
  await changeRole(adminApi, account, 'viewer')
  const page = await signIn(account, `/projects/${chat.project.id}`)
  await page.getByRole('link', { name: /Cart review/ }).click()

  await expect(turn(page, 1).getByText('Looking')).toBeVisible()
  await expect(page.getByText('Your role does not allow sending prompts')).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Cancel turn' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'New Chat Thread' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Actions for this Chat Thread' })).toHaveCount(0)
  await signalRunner(stack.runnerDirectory, prompt)
  await expect(turn(page, 1).getByText(/^\s*Took /)).toBeVisible()
})

test('hides a Chat Thread from every other member, even with a known link', async ({
  adminApi,
  apiAs,
  engineerApi,
  signIn,
}) => {
  const owner = await createAccount(adminApi, newAccount('Oki Owner'), 'qa_engineer')
  const chat = await createChatStage(adminApi, {
    creatorApi: engineerApi,
    ownerApi: await apiAs(owner),
    members: [roleAccounts.admin],
  })
  const prompt = uniqueText('Look at the cart')
  await chat.sendPrompt(prompt)
  await chat.waitUntilIdle()

  for (const account of [owner, roleAccounts.viewer, roleAccounts.admin]) {
    const page = await signIn(account, chat.path)
    await expect(page.getByText('This Chat Thread no longer exists')).toBeVisible()
    await expect(page.getByText('or it is not one of yours')).toBeVisible()
    await expect(page.getByText('No chats yet')).toBeVisible()
    await expect(page.getByText('Cart review')).toHaveCount(0)
    await expect(page.getByText(prompt)).toHaveCount(0)
    await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveCount(0)
    await expect(page.getByRole('button', { name: 'Actions for this Chat Thread' })).toHaveCount(0)
  }
  const creator = await signIn('qa_engineer', chat.path)
  await expect(turn(creator, 1)).toContainText(prompt)
})

test('says that chats are private, and lists them without names', async ({
  adminApi,
  engineerApi,
  signIn,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const page = await signIn('qa_engineer', `/projects/${chat.project.id}/chat`)

  await expect(page.getByText('Only you can see your chats')).toBeVisible()
  const link = page.getByRole('link', { name: /Cart review/ })
  await expect(link).toBeVisible()
  await expect(link).not.toContainText('Quinn Engineer')
  await page.getByRole('button', { name: 'New Chat Thread' }).click()
  await expect(page.getByRole('dialog', { name: 'New Chat Thread' })).toContainText(
    'Only you can open it',
  )
})

test('hostile text of the agent loads nothing and runs nothing', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = uniqueText('Read the web page')
  const hostile = [
    '![pixel](https://evil.example/pixel.png)',
    '<img src="https://evil.example/raw.png" onerror="document.title=\'owned\'">',
    '<script>document.title="owned"</script>',
    '[run](javascript:document.title="owned")',
    '[docs](https://docs.example/)',
  ].join('\n\n')
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      { text: hostile },
      { tool: { name: 'WebFetch', input: { url: hostile }, output: hostile } },
      { text: 'The end' },
    ],
  })
  const page = await signIn('qa_engineer', chat.path)
  const requests: string[] = []
  page.on('request', (request) => requests.push(request.url()))
  await chat.sendPrompt(prompt)
  await expect(turn(page, 1).getByText('The end')).toBeVisible()
  await turn(page, 1).getByRole('button', { name: '1 tool call' }).click()
  await turn(page, 1)
    .getByRole('button', { name: /WebFetch/ })
    .click()
  await expect(turn(page, 1).getByText('Output')).toBeVisible()

  await expect(
    turn(page, 1).getByText('<script>document.title="owned"</script>').first(),
  ).toBeVisible()
  await expect(turn(page, 1).getByRole('link', { name: 'docs' })).toHaveAttribute(
    'href',
    'https://docs.example/',
  )
  await expect(turn(page, 1).getByRole('link', { name: 'run' })).toHaveCount(0)
  await expect(turn(page, 1).getByRole('img')).toHaveCount(0)
  await expect(page).not.toHaveTitle('owned')
  expect(requests.filter((url) => url.includes('evil.example'))).toEqual([])
})

test('sends a screenshot and notes to the model and reopens them from history', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const page = await signIn('qa_engineer', chat.path)
  await chooseAuthProfile(page, chat.authProfile.name)
  const prompt = uniqueText('Compare the screenshot to the expected result')
  const png =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII='
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [{ text: 'Reviewed both files.' }],
  })
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Attach files' }).click()
  const dialog = await chooser
  await dialog.setFiles([
    { name: 'cart.png', mimeType: 'image/png', buffer: Buffer.from(png, 'base64') },
    { name: 'steps.txt', mimeType: 'text/plain', buffer: Buffer.from('Add two items') },
  ])
  await expect(page.getByRole('img', { name: 'cart.png' })).toBeVisible()
  await expect(page.getByText('steps.txt')).toBeVisible()
  await sendPrompt(page, prompt)
  await expect(turn(page, 1).getByText(/^\s*Took /)).toBeVisible()
  const [request] = await runnerRequests(stack.runnerDirectory, prompt)
  if (!request) throw new Error('The runner received no prompt')
  const { message } = JSON.parse(request.stdin)
  expect(message.content).toContainEqual({
    type: 'image',
    source: { type: 'base64', media_type: 'image/png', data: png },
  })
  expect(request.stdin).toContain('Add two items')
  const history = await engineerApi.get(`${chat.apiPath}/turns`)
  expect((await history.json()).items[0].attachments[0]).not.toHaveProperty('data')
  await page.reload()
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download steps.txt' }).click()
  expect((await download).suggestedFilename()).toBe('steps.txt')
  await page.getByRole('button', { name: 'View cart.png' }).click()
  await expect(page.getByRole('dialog').getByRole('img')).toHaveAttribute(
    'src',
    `data:image/png;base64,${png}`,
  )
})

test('pastes and removes a screenshot and rejects oversized text without losing the draft', async ({
  adminApi,
  engineerApi,
  signIn,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const page = await signIn('qa_engineer', chat.path)
  await page.setViewportSize({ width: 390, height: 844 })
  const prompt = page.getByRole('textbox', { name: 'Prompt' })
  await prompt.fill('Check this screenshot')
  await prompt.evaluate((input) => {
    const clipboardData = new DataTransfer()
    const canvas = document.createElement('canvas')
    const bytes = Uint8Array.from(atob(canvas.toDataURL().split(',')[1] ?? ''), (c) =>
      c.charCodeAt(0),
    )
    clipboardData.items.add(new File([bytes], 'paste.png', { type: 'image/png' }))
    input.dispatchEvent(
      new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }),
    )
  })
  await expect(page.getByRole('img', { name: 'paste.png' })).toBeVisible()
  await page.getByRole('button', { name: 'Remove paste.png' }).click()
  await expect(page.getByRole('img', { name: 'paste.png' })).toHaveCount(0)
  const chooser = page.waitForEvent('filechooser')
  await page.getByRole('button', { name: 'Attach files' }).click()
  const dialog = await chooser
  await dialog.setFiles({
    name: 'large.log',
    mimeType: 'text/plain',
    buffer: Buffer.alloc(131073, 65),
  })
  await expect(page.getByText('Text files must total 128 KiB or less.')).toBeVisible()
  await expect(prompt).toHaveValue('Check this screenshot')
})
