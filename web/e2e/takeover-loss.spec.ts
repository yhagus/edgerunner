import { livePreview } from './support/live-preview'
import { followScreenInput } from './support/runner'
import { launchControllableRun, takeControl } from './support/takeovers'
import { expect, test } from './support/test'

test.use({ serverSettings: { TAKEOVER_RECONNECT_GRACE: '2s', TAKEOVER_LOCK_TTL: '5s' } })

test('control ends when the connection of the holder stays away', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const live = await launchControllableRun(adminApi, stack.runnerDirectory)
  const page = await signIn('qa_engineer', live.run.path)
  const colleague = await signIn('admin', live.run.path)
  await takeControl(page)
  await expect(livePreview(colleague)).toContainText('Quinn Engineer has control.')

  await page.context().setOffline(true)
  stack.dashboard.cutWebSockets()
  await expect(livePreview(page)).toContainText('Your connection broke')
  await expect(livePreview(colleague)).toContainText(
    'Quinn Engineer lost the connection, and with it control.',
    { timeout: 10_000 },
  )
  await takeControl(colleague)

  await page.context().setOffline(false)
  await expect(livePreview(page)).toContainText('Administrator has control.', { timeout: 15_000 })
  const input = await followScreenInput(stack.runnerDirectory)
  await livePreview(page).locator('canvas').click({ force: true })
  await page.keyboard.type('no')
  await livePreview(colleague).getByRole('button', { name: 'Hand back' }).click()
  await expect(livePreview(page)).toContainText('Administrator handed control back.')
  expect(await input.inputs()).toEqual([])
  await live.signal('acted')
  await live.signal('over')
})
