import type { APIRequestContext } from '@playwright/test'
import { expectScreen, livePreview } from './support/live-preview'
import { followScreenInput } from './support/runner'
import { expect, test } from './support/test'
import { createTestRunStage, testEnded, testStarted, testsFound } from './support/test-runs'

const red = '#ff0000'
const blue = '#0000ff'

/** Launches a run whose test is busy until the signal `acted`, then blue until `over`. */
async function launchLiveRun(adminApi: APIRequestContext, runnerDirectory: string) {
  const stage = await createTestRunStage(adminApi, runnerDirectory)
  const signingIn = { title: 'signs in' }
  await stage.script([
    testsFound(1),
    testStarted(signingIn),
    { screen: { color: red } },
    stage.waitFor('acted'),
    { screen: { color: blue } },
    stage.waitFor('over'),
    testEnded(signingIn, 'passed'),
  ])
  return { ...stage, run: await stage.launch({ mode: 'ui_live' }) }
}

test('one person takes control while everybody else watches, and hands it back', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const live = await launchLiveRun(adminApi, stack.runnerDirectory)
  const holder = await signIn('qa_engineer', live.run.path)
  const colleague = await signIn('admin', live.run.path)
  const viewer = await signIn('viewer', live.run.path)
  for (const page of [holder, colleague, viewer]) await expectScreen(livePreview(page), red)
  const input = await followScreenInput(stack.runnerDirectory)

  const preview = livePreview(holder)
  await preview.getByRole('button', { name: 'Take control' }).click()
  await expect(preview.getByText('You have control')).toBeVisible()
  await expect(preview.getByText('The tests pause after the step that is under way')).toBeVisible()
  await expect(preview).toContainText('What you type is removed from the results of this Test Run')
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
  await expect.poll(input.pressedKeys).toEqual([...'ok'].map((letter) => letter.charCodeAt(0)))
  expect((await input.inputs()).some(({ buttons }) => buttons === 1)).toBe(true)

  await preview.getByRole('button', { name: 'Hand back' }).click()
  for (const page of [holder, colleague, viewer]) await expectScreen(livePreview(page), blue)
  await expect(livePreview(viewer)).toContainText('Quinn Engineer handed control back')
  await expect(livePreview(viewer).getByRole('button', { name: 'Take control' })).toBeHidden()
  await expect(livePreview(colleague).getByRole('button', { name: 'Take control' })).toBeVisible()
  await live.signal('over')
})
