import type { APIRequestContext, Page } from '@playwright/test'
import { createChatStage } from './support/chats'
import { expectScreen, livePreview } from './support/live-preview'
import {
  followScreenInput,
  forgetAgentBrowser,
  scriptAgentBrowser,
  scriptRunner,
  signalRunner,
} from './support/runner'
import { launchControllableRun, takeControl } from './support/takeovers'
import { expect, test } from './support/test'

const agentBrowser = "Agent's browser"
const red = '#ff0000'
const blue = '#0000ff'
const keysyms = { tab: 0xff09, escape: 0xff1b, enter: 0xff0d, control: 0xffe3 }

function codesOf(text: string): number[] {
  return [...text].map((letter) => letter.charCodeAt(0))
}

/** The page learns nothing about control from now on, as when it loads between two events. */
async function silenceEvents(page: Page) {
  await page.addInitScript(() => {
    window.EventSource = class extends EventTarget {
      static readonly CLOSED = 2
      readyState = 0
      close() {}
    } as unknown as typeof EventSource
  })
}

test('the owner takes control while everybody else watches, and hands it back', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const holder = await signIn('qa_engineer', live.run.path)
  const colleague = await signIn('admin', live.run.path)
  const viewer = await signIn('viewer', live.run.path)
  for (const page of [holder, colleague, viewer]) await expectScreen(livePreview(page), red)
  const input = await followScreenInput(stack.runnerDirectory)

  const preview = livePreview(holder)
  await preview.getByRole('button', { name: 'Take control' }).click()
  await expect(preview.getByText('You have control')).toBeVisible()
  await expect(preview.getByText('The tests pause after the step that is under way')).toBeVisible()
  await expect(preview).toContainText('What you type is removed from the results')
  await live.signal('acted')
  await expect(preview.getByText('The tests are paused')).toBeVisible()
  for (const page of [colleague, viewer]) {
    await expect(livePreview(page)).toContainText('Quinn Engineer has control')
    await expect(livePreview(page)).toContainText('The tests are paused')
    await expect(livePreview(page).getByRole('button', { name: 'Take control' })).toBeHidden()
    await livePreview(page).locator('canvas').click({ force: true })
    await page.keyboard.type('no')
  }

  await preview.locator('canvas').click()
  await holder.keyboard.type('ok')
  await expect.poll(input.pressedKeys).toEqual(codesOf('ok'))
  expect((await input.inputs()).some(({ buttons }) => buttons === 1)).toBe(true)

  await preview.getByRole('button', { name: 'Hand back' }).click()
  for (const page of [holder, colleague, viewer]) await expectScreen(livePreview(page), blue)
  await expect(livePreview(viewer)).toContainText('Quinn Engineer handed control back')
  for (const page of [colleague, viewer]) {
    await expect(livePreview(page).getByRole('button', { name: 'Take control' })).toBeHidden()
  }
  await expect(preview.getByRole('button', { name: 'Take control' })).toBeVisible()
  await live.signal('over')
})

test('says so on a device of the owner that was too late', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const holder = await signIn('qa_engineer', live.run.path)
  await expectScreen(livePreview(holder), red)
  const late = await signIn('qa_engineer')
  await silenceEvents(late)
  await late.goto(live.run.path)
  await expectScreen(livePreview(late), red)
  await takeControl(holder)

  await livePreview(late).getByRole('button', { name: 'Take control' }).click()
  await expect(late.getByText('You did not get control', { exact: true })).toBeVisible()
  await expect(
    late.getByText('Quinn Engineer has control of the browser.', { exact: true }),
  ).toBeVisible()
  await expect(livePreview(late)).toContainText(
    'You have control in another tab or on another device. Here you only watch.',
  )
  await expect(livePreview(holder)).toContainText('You have control.')
  await live.signal('acted')
  await live.signal('over')
})

test('a second tab of the holder only watches, and leaving the page hands control back', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const page = await signIn('qa_engineer', live.run.path)
  await takeControl(page)
  const input = await followScreenInput(stack.runnerDirectory)

  const secondTab = await page.context().newPage()
  await secondTab.goto(live.run.path)
  await expectScreen(livePreview(secondTab), red)
  await expect(livePreview(secondTab)).toContainText(
    'You have control in another tab or on another device. Here you only watch.',
  )
  await expect(livePreview(secondTab).getByRole('button', { name: 'Hand back' })).toBeHidden()
  await livePreview(secondTab).locator('canvas').click({ force: true })
  await secondTab.keyboard.type('no')
  await livePreview(page).locator('canvas').click()
  await page.keyboard.type('ok')
  await expect.poll(input.pressedKeys).toEqual(codesOf('ok'))

  await page.getByRole('link', { name: 'All Test Runs' }).click()
  const question = page.getByRole('dialog', { name: 'Hand control back?' })
  await question.getByRole('button', { name: 'Cancel' }).click()
  await expect(question).toBeHidden()
  await expect(livePreview(page)).toContainText('You have control.')
  await page.getByRole('link', { name: 'All Test Runs' }).click()
  await question.getByRole('button', { name: 'Hand back and leave' }).click()
  await expect(page.getByRole('link', { name: 'New Test Run' })).toBeVisible()
  await expect(livePreview(secondTab)).toContainText('You handed control back.')

  await takeControl(secondTab)
  await secondTab.reload()
  await expect(livePreview(secondTab)).toContainText('You handed control back.')
  await live.signal('acted')
  await live.signal('over')
})

test('goes on typing after the connection broke', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const page = await signIn('qa_engineer', live.run.path)
  await takeControl(page)
  const preview = livePreview(page)
  const input = await followScreenInput(stack.runnerDirectory)
  await preview.locator('canvas').click()
  await page.keyboard.type('a')

  stack.dashboard.cutWebSockets()
  await expect(preview).toContainText('You keep control if it is back within a few seconds')
  await expect(preview.getByText('Live', { exact: true })).toBeVisible()
  await expect(preview.locator('canvas')).toBeFocused()
  await expect(async () => {
    await page.keyboard.type('b')
    expect(await input.pressedKeys()).toContain('b'.charCodeAt(0))
  }).toPass()
  await expect(preview).toContainText('You have control.')
  await live.signal('acted')
  await live.signal('over')
})

test('takes control, types and leaves the screen with the keyboard alone', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const page = await signIn('qa_engineer', live.run.path)
  const preview = livePreview(page)
  const controls = preview.getByRole('group', { name: 'Control of the browser' })
  await expectScreen(preview, red)
  const input = await followScreenInput(stack.runnerDirectory)

  await preview.getByRole('button', { name: 'full size' }).press('Enter')
  const dialog = page.getByRole('dialog', { name: 'Live preview' })
  await dialog.getByRole('button', { name: 'Take control' }).press('Enter')
  const fullSizeControls = dialog.getByRole('group', { name: 'Control of the browser' })
  await expect(fullSizeControls).toBeFocused()
  await dialog.getByRole('button', { name: 'Type in the browser' }).press('Enter')
  await expect(dialog.locator('canvas')).toBeFocused()
  for (const key of ['Tab', 'Escape', 'a']) await page.keyboard.press(key)
  await expect.poll(input.pressedKeys).toEqual([keysyms.tab, keysyms.escape, 'a'.charCodeAt(0)])

  await page.keyboard.press('Control+Alt+Enter')
  await expect(fullSizeControls).toBeFocused()
  await expect.poll(input.heldKeys).toEqual([])
  expect(await input.pressedKeys()).not.toContain(keysyms.enter)
  await page.keyboard.press('Escape')
  await expect(dialog).toBeHidden()
  await expect(preview).toContainText('You have control.')

  await preview.getByRole('button', { name: 'Hand back' }).press('Enter')
  await expect(controls).toContainText('You handed control back.')
  await expect(controls).toBeFocused()
  await live.signal('acted')
  await live.signal('over')
})

test('sends a text and single keys, for what cannot be pasted', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
    launcherApi: engineerApi,
  })
  const page = await signIn('qa_engineer', live.run.path)
  await takeControl(page)
  const preview = livePreview(page)
  const input = await followScreenInput(stack.runnerDirectory)

  await preview.getByRole('button', { name: 'Send text' }).click()
  await preview.getByLabel('Text to type in the browser').fill('Zoë 42')
  await preview.getByRole('button', { name: 'Send', exact: true }).click()
  await expect(preview.getByLabel('Text to type in the browser')).toHaveValue('')
  await preview.getByRole('button', { name: 'Press Tab' }).click()
  await expect.poll(input.pressedKeys).toEqual([...codesOf('Zoë 42'), keysyms.tab])
  await live.signal('acted')
  await live.signal('over')
})

/**
 * Creates a Chat Thread whose agent opens a red browser. It is busy with that until the
 * signal `opened`. It turns blue at `acted` and closes at `close`.
 */
async function createControllableChat(
  adminApi: APIRequestContext,
  creatorApi: APIRequestContext,
  runnerDirectory: string,
) {
  const chat = await createChatStage(adminApi, { creatorApi })
  const prompt = `Explore ${chat.thread.id}`
  await scriptAgentBrowser(runnerDirectory, [
    { screen: { color: red } },
    { waitFor: `${prompt} opened` },
    { answer: { url: 'https://dev.acme.test/', title: 'Shop', snapshot: '- button "Buy"' } },
    { waitFor: `${prompt} acted` },
    { screen: { color: blue } },
  ])
  await scriptRunner(runnerDirectory, {
    match: prompt,
    turn: [
      { tool: { name: 'browser_explore', input: {} } },
      { waitFor: `${prompt} close` },
      { tool: { name: 'browser_explore', input: { close: true } } },
    ],
  })
  return {
    ...chat,
    prompt,
    signal: (name: string) => signalRunner(runnerDirectory, `${prompt} ${name}`),
  }
}

test("takes control of the agent's browser while the agent waits", async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createControllableChat(adminApi, engineerApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', chat.path)
  await chat.sendPrompt(chat.prompt)
  await chat.signal('opened')

  const preview = livePreview(page, agentBrowser)
  await expectScreen(preview, red)
  // The conversation is private, but every member can watch the Test Run.
  const runPath = await preview
    .getByRole('link', { name: 'Open its Test Run' })
    .getAttribute('href')
  const viewer = await signIn('viewer', runPath ?? '')
  await expectScreen(livePreview(viewer), red)
  await preview.getByRole('button', { name: 'Take control' }).click()
  await expect(preview).toContainText('You have control. The agent waits')
  await expect(livePreview(viewer)).toContainText('Quinn Engineer has control.')
  const input = await followScreenInput(stack.runnerDirectory)
  await preview.locator('canvas').click()
  await page.keyboard.type('ok')
  await expect.poll(input.pressedKeys).toEqual(codesOf('ok'))

  // Reading the conversation in between does not cost control.
  await preview.getByRole('button', { name: 'Hide the browser' }).click()
  await expect(preview).toContainText('You still have control')
  await expect(preview.locator('canvas')).toBeHidden()
  await preview.getByRole('button', { name: 'Show' }).click()
  await expect(preview).toContainText('You have control. The agent waits')
  await preview.locator('canvas').click()
  await page.keyboard.type('go')
  await expect.poll(input.pressedKeys).toEqual(codesOf('okgo'))
  await preview.getByRole('link', { name: 'Open its Test Run' }).click()
  const question = page.getByRole('dialog', { name: 'Hand control back?' })
  await question.getByRole('button', { name: 'Cancel' }).click()
  await expect(livePreview(viewer)).toContainText('Quinn Engineer has control.')

  await chat.signal('acted')
  await preview.getByRole('button', { name: 'Hand back' }).click()
  await expectScreen(livePreview(viewer), blue)
  await chat.signal('close')
  await expect(preview).toBeHidden()
  await forgetAgentBrowser(stack.runnerDirectory)
})

test("follows control of the agent's browser with the events of the chat alone", async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const chat = await createControllableChat(adminApi, engineerApi, stack.runnerDirectory)
  const holder = await signIn('qa_engineer', chat.path)
  const otherDevice = await signIn('qa_engineer')
  const followed: string[] = []
  otherDevice.on('request', (request) => {
    const { pathname } = new URL(request.url())
    if (pathname.endsWith('/event-links')) followed.push(pathname)
  })
  await otherDevice.goto(chat.path)
  await chat.sendPrompt(chat.prompt)
  const holderPreview = livePreview(holder, agentBrowser)
  const otherPreview = livePreview(otherDevice, agentBrowser)
  await expectScreen(holderPreview, red)
  await expectScreen(otherPreview, red)

  const watching = 'You have control in another tab or on another device. Here you only watch.'
  const pausing = `${watching} The agent waits after the step that is under way.`
  await holderPreview.getByRole('button', { name: 'Take control' }).click()
  await expect(otherPreview).toContainText(pausing)
  await otherDevice.reload()
  await expect(otherPreview).toContainText(pausing)
  await chat.signal('opened')
  await expect(otherPreview).toContainText(`${watching} The agent waits.`)

  await holderPreview.getByRole('button', { name: 'Hand back' }).click()
  await expect(otherPreview).toContainText('You handed control back.')
  await otherDevice.reload()
  await expect(otherPreview).toContainText('You handed control back.')
  expect(new Set(followed)).toEqual(new Set([`${chat.apiPath}/event-links`]))

  await chat.signal('acted')
  await chat.signal('close')
  await expect(otherPreview).toBeHidden()
  await forgetAgentBrowser(stack.runnerDirectory)
})

test.describe('on a phone', () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 844 } })

  test('taps on the screen and types in a field', async ({
    adminApi,
    engineerApi,
    signIn,
    stack,
  }) => {
    const live = await launchControllableRun(adminApi, stack.runnerDirectory, {
      launcherApi: engineerApi,
    })
    const page = await signIn('qa_engineer', live.run.path)
    await takeControl(page)
    const preview = livePreview(page)
    const input = await followScreenInput(stack.runnerDirectory)

    await preview.locator('canvas').tap()
    await expect
      .poll(async () => (await input.inputs()).filter(({ buttons }) => buttons === 1).length)
      .toBeGreaterThan(0)
    await preview.getByLabel('Text to type in the browser').fill('123')
    await preview.getByRole('button', { name: 'Send', exact: true }).tap()
    await expect.poll(input.pressedKeys).toEqual(codesOf('123'))
    await live.signal('acted')
    await live.signal('over')
  })
})
