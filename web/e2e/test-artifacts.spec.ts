import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { changeDatabase, workerDatabase } from './support/database'
import { createChatStage, createChatThread } from './support/chats'
import { livePreview } from './support/live-preview'
import { forgetAgentBrowser, scriptAgentBrowser, scriptRunner } from './support/runner'
import { takeControl } from './support/takeovers'
import { createSecret } from './support/target-environments'
import { expect, test } from './support/test'
import { createSampleTestRun, createTestRunStage } from './support/test-runs'

/** Makes the first signed URL that the page gets one that expired, as after ten minutes. */
async function expireFirstLink(page: Page) {
  await page.route(
    '**/api/v1/artifacts/*/links',
    async (route) => {
      const response = await route.fetch()
      const { url } = await response.json()
      const expiredUrl = url.replace(/signed\/[^/]+/, 'signed/expired')
      await route.fulfill({
        response,
        json: { url: expiredUrl, expiresAt: '2020-01-01T00:00:00Z' },
      })
    },
    { times: 1 },
  )
}

test.afterEach(({ stack }) => forgetAgentBrowser(stack.runnerDirectory))

test('shows the creator of a Chat Thread what the agent did and saw in an exploration', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createChatStage(adminApi, { creatorApi: engineerApi })
  const prompt = `Explore the shop of ${chat.thread.id}`
  await scriptAgentBrowser(stack.runnerDirectory, [
    { answer: { url: 'https://dev.acme.test/', title: 'Shop', snapshot: '- button "Buy"' } },
  ])
  await scriptRunner(stack.runnerDirectory, {
    match: prompt,
    turn: [
      { tool: { name: 'browser_explore', input: {} } },
      { tool: { name: 'browser_explore', input: { close: true } } },
    ],
  })
  await chat.sendPrompt(prompt)
  await chat.waitUntilIdle()

  const page = await signIn('qa_engineer', `/projects/${chat.project.id}/test-runs`)
  await page
    .getByRole('row')
    .filter({ hasText: 'Exploration by the agent' })
    .getByRole('link')
    .click()
  await page.getByRole('tab', { name: 'Artifacts' }).click()
  await page
    .getByRole('region', { name: 'Logs' })
    .getByRole('link', { name: 'Agent transcript' })
    .click()

  await expect(page.getByRole('heading', { name: 'Agent transcript' })).toBeVisible()
  const transcript = page.getByRole('textbox', { name: 'Source of agent-transcript.txt' })
  await expect(transcript).toContainText('The agent asked for:')
  await expect(transcript).toContainText('button "Buy"')
})

test('embeds the report in an origin of its own', async ({ adminApi, signIn, stack }) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn('viewer', sample.run.path)
  await page.getByRole('tab', { name: 'Artifacts' }).click()
  await expect(page.getByText('Screenshots and videos can show Environment Secrets')).toBeVisible()
  await page.getByRole('link', { name: 'Playwright report' }).click()

  const report = page.frameLocator('iframe[title="Playwright report"]')
  await report.getByRole('link', { name: 'adds up the cart' }).first().click()
  const screenshot = report.locator('img[src$=".png"]').first()
  await screenshot.scrollIntoViewIfNeeded()
  await expect(screenshot).toHaveJSProperty('complete', true)
  await expect(screenshot).not.toHaveJSProperty('naturalWidth', 0)
  expect(await report.locator('html').evaluate(() => window.origin)).toBe('null')

  await page.getByRole('link', { name: 'Artifacts of the Test Run' }).click()
  await expect(page.getByRole('link', { name: 'Playwright report' })).toBeVisible()
})

test('offers a new link once that of the report has expired', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn('viewer')
  await expireFirstLink(page)
  await page.goto(sample.artifactPath(({ contentType }) => contentType.startsWith('text/html')))
  const frame = page.getByTitle('Playwright report')
  await expect(frame).toHaveAttribute('src', /signed\/expired/)

  await page.getByRole('button', { name: 'Reload the report' }).click()

  await expect(page.getByRole('button', { name: 'Reload the report' })).toHaveCount(0)
  await expect(
    page.frameLocator('iframe[title="Playwright report"]').getByText('adds up the cart').first(),
  ).toBeVisible()
})

test('plays a video from any place, also with an expired link', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn('viewer')
  await expireFirstLink(page)
  await page.goto(sample.artifactPath(({ kind }) => kind === 'video'))

  const video = page.locator('video')
  await expect(video).toHaveJSProperty('error', null)
  await expect.poll(() => video.evaluate((element: HTMLVideoElement) => element.readyState)).toBe(4)
  const reached = await video.evaluate(
    (element: HTMLVideoElement) =>
      new Promise((resolve) => {
        element.addEventListener('seeked', () => resolve(element.currentTime), { once: true })
        element.currentTime = 1
      }),
  )
  expect(reached).toBe(1)
})

test('shows a screenshot, a log and a JSON report', async ({ adminApi, signIn, stack }) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn(
    'viewer',
    sample.artifactPath(({ kind }) => kind === 'screenshot'),
  )
  await expect(page.getByRole('img', { name: /Screenshot/ })).toHaveJSProperty('naturalWidth', 640)

  await page.goto(sample.artifactPath(({ name }) => name === 'report.json'))
  await expect(page.getByLabel('Source of report.json')).toContainText('"config"')

  await page.goto(sample.artifactPath(({ name }) => name === 'run.log'))
  await expect(page.getByLabel('Source of run.log')).toContainText('Running 1 test using 1 worker')
  const download = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download run.log' }).click()
  expect((await download).suggestedFilename()).toBe('run.log')
})

test('opens a trace in the viewer of the dashboard', async ({ adminApi, signIn, stack }) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn(
    'viewer',
    sample.artifactPath(({ kind }) => kind === 'trace'),
  )
  const viewer = page.frameLocator('iframe[title="Playwright trace viewer"]')

  await viewer.getByText('Expect "toBeVisible"').first().click()

  await expect(
    viewer.frameLocator('iframe.snapshot-visible').getByRole('heading', { name: 'Your cart' }),
  ).toBeVisible()
})

test('keeps the content of traces from running and from loading unasked', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn(
    'viewer',
    sample.artifactPath(({ kind }) => kind === 'trace'),
  )
  const viewer = page.frameLocator('iframe[title="Playwright trace viewer"]')
  await expect(viewer.getByText('Expect "toBeVisible"').first()).toBeVisible()

  // What a trace could try if it got markup into the page of the viewer. This
  // one has a script among its attachments.
  const outcomes = await viewer.locator('body').evaluate(async (body) => {
    const contentsUrl = performance
      .getEntriesByType('resource')
      .map(({ name }) => name)
      .find((name) => name.includes('/contexts?'))
    const contents = await (await fetch(contentsUrl ?? '')).text()
    const [, scriptFile] = /"cart\.js"[^}]*?(attachments\/\w+)/.exec(contents) ?? []
    const trace = new URL(contentsUrl ?? '').searchParams.get('trace') ?? ''
    const scriptUrl = `file/${scriptFile}?${new URLSearchParams({ trace, dn: 'cart.js', dct: 'text/javascript' })}`

    const outcomeOf = (url: string) =>
      new Promise((resolve) => {
        const script = document.createElement('script')
        script.src = url
        script.addEventListener('load', () => resolve('ran'))
        script.addEventListener('error', () => resolve('refused'))
        body.append(script)
      })
    const inline = document.createElement('script')
    inline.textContent = 'document.documentElement.dataset.inline = "ran"'
    body.append(inline)
    const viewerFile = document.querySelector<HTMLScriptElement>('script[src]')?.src ?? ''
    return {
      isInTrace: (await fetch(scriptUrl)).ok,
      ofTrace: await outcomeOf(scriptUrl),
      inline: document.documentElement.dataset.inline ?? 'refused',
      ofViewer: await outcomeOf(viewerFile),
      traceByLink: (await fetch('contexts?trace=/trace.zip')).status,
    }
  })
  expect(outcomes).toEqual({
    isInTrace: true,
    ofTrace: 'refused',
    inline: 'refused',
    ofViewer: 'ran',
    traceByLink: 403,
  })
})

test('says that a Test Artifact is gone', async ({ adminApi, signIn, stack }) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const page = await signIn('viewer', `${sample.run.path}/artifacts/${randomUUID()}`)
  await expect(page.getByText('This Test Artifact no longer exists')).toBeVisible()

  // It expires after the page listed it.
  await page.route('**/api/v1/artifacts/*/links', (route) =>
    route.fulfill({
      status: 404,
      json: { statusCode: 404, errorCode: 'NOT_FOUND', message: 'Not found' },
    }),
  )
  await page.goto(sample.artifactPath(({ kind }) => kind === 'video'))
  await expect(page.getByText('This Test Artifact no longer exists')).toBeVisible()
})

test('names the files that were not stored', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  // Only with secrets is there anything to look for in the files.
  await createSecret(adminApi, stage.environment, 'QA_PASSWORD')
  await stage.script([
    { write: { path: 'test-results/cart/trace.zip', content: 'PK\u0003\u0004 damaged' } },
    { write: { path: 'test-results/cart/notes.txt', content: 'kept' } },
    { exit: 1 },
  ])
  const run = await stage.launch()
  await stage.waitUntilOver(run.id)
  const page = await signIn('viewer', `${run.path}?tab=artifacts`)

  await expect(page.getByRole('link', { name: 'test-results/cart/notes.txt' })).toBeVisible()
  const omitted = page.getByRole('region', { name: 'Files that were not stored' })
  await expect(omitted).toContainText('1 file was not stored')
  await expect(omitted).toContainText('test-results/cart/trace.zip')
  await expect(omitted).toContainText('secrets could not be removed')
})

test('says when a file may contain the session of a person who had control', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const steps = [
    { screen: { color: '#ff0000' } },
    stage.waitFor('acted'),
    { write: { path: 'test-results/cart/notes.txt', content: 'signed in' } },
  ]
  await stage.script(steps, { sessionUnknown: true })
  const run = await stage.launch({ mode: 'ui_live' }, engineerApi)
  const page = await signIn('qa_engineer', run.path)
  await takeControl(page)
  await stage.signal('acted')
  await livePreview(page).getByRole('button', { name: 'Hand back' }).click()
  await stage.waitUntilOver(run.id)

  await page.goto(`${run.path}?tab=artifacts`)
  const notes = page
    .getByRole('region', { name: 'Files that were not stored' })
    .getByRole('listitem')
    .filter({ hasText: 'test-results/cart/notes.txt' })
  await expect(notes).toContainText('may contain the session of a person who had control')
})

test('replays a recorded run in chat and opens its launch settings', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const sample = await createSampleTestRun(adminApi, stack.runnerDirectory)
  const thread = await createChatThread(adminApi, sample.environment, 'Check the cart')
  // The recorded sample is launched outside chat. Give it the same origin as an agent run.
  await changeDatabase(
    workerDatabase(),
    `UPDATE test_runs SET chat_thread_id = '${thread.id}' WHERE id = '${sample.run.id}'`,
  )
  const page = await signIn('admin', `/projects/${sample.project.id}/chat/${thread.id}`)
  await page.getByRole('button', { name: 'Test Runs', exact: true }).click()
  const history = page.getByRole('complementary', { name: 'Test Runs in this chat' })
  await expect(history.getByRole('link', { name: 'View trace' })).toHaveAttribute(
    'href',
    sample.artifactPath((file) => file.kind === 'trace'),
  )
  await history.getByRole('button', { name: 'Replay video' }).click()
  const video = history.locator('video')
  await expect(video).toBeVisible()
  await video.evaluate((player: HTMLVideoElement) => {
    player.muted = true
    return player.play()
  })
  await expect
    .poll(() => video.evaluate((player: HTMLVideoElement) => player.currentTime))
    .toBeGreaterThan(0)
  const time = await video.evaluate((player: HTMLVideoElement) => {
    player.pause()
    return player.currentTime
  })
  await history.getByRole('button', { name: 'Details' }).click()
  const dialog = page.getByRole('dialog')
  await expect(dialog.locator('video')).toBeVisible()
  await expect(dialog.locator('video')).toHaveJSProperty('currentTime', time)
  await expect(dialog.getByText('Target Environment', { exact: true })).toBeVisible()
  await expect.poll(async () => (await dialog.boundingBox())?.width ?? 0).toBeGreaterThan(1000)
  await expect(dialog).toHaveCSS('opacity', '1')
  await page.keyboard.press('Escape')
  await expect(video).toHaveJSProperty('currentTime', time)
  await history.getByRole('button', { name: 'Hide video' }).click()
  await expect(video).toHaveCount(0)
  await history.getByRole('link', { name: 'Run again' }).click()
  await expect(page).toHaveURL(/test-runs\/new\?/)
  expect(new URL(page.url()).searchParams.get('tag')).toBe(sample.tag)
})
