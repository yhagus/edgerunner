import type { Page } from '@playwright/test'
import { recordApiResponses } from './support/api-responses'
import {
  createRunPreset,
  createScheduledRun,
  dispatchTimeout,
  makeScheduledRunDue,
} from './support/scheduled-runs'
import { test as base, expect } from './support/test'
import { createTestRunStage, testEnded, testStarted, testsFound } from './support/test-runs'
import { startWebhookReceiver } from './support/webhook-receiver'
import type { WebhookReceiver } from './support/webhook-receiver'

const test = base.extend<{ receiver: WebhookReceiver }>({
  // Playwright reads the fixtures of a test from this parameter.
  // oxlint-disable-next-line no-empty-pattern
  receiver: async ({}, use) => {
    const receiver = await startWebhookReceiver()
    await use(receiver)
    receiver.close()
  },
})

function scheduleItem(page: Page, name: string) {
  return page.getByRole('list', { name: 'Scheduled Runs' }).getByRole('listitem', { name })
}

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

test('schedules a Run Preset in a time zone, and switches it off and on', async ({
  adminApi,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  await createRunPreset(adminApi, stage.environment, { name: 'Regression' })
  const page = await signIn('qa_engineer', stage.path)

  await page.getByRole('link', { name: 'Scheduled Runs' }).click()
  await page.getByRole('button', { name: 'New Scheduled Run' }).click()
  const form = page.getByRole('dialog', { name: 'New Scheduled Run' })
  await form.getByLabel('Name').fill('Mornings')
  await form.getByRole('button', { name: 'Monday to Friday' }).click()
  await form.getByRole('button', { name: 'Time zone' }).click()
  await page.getByPlaceholder('Find a time zone').fill('Jakarta')
  await page.getByRole('option', { name: 'Asia/Jakarta' }).click()
  const preview = form.getByRole('region', { name: 'Next times' })
  await expect(preview).toContainText('Monday to Friday at 06:00')
  await expect(preview).toContainText('Times in Asia/Jakarta')
  await expect(preview.getByRole('listitem')).toHaveText([/06:00$/, /06:00$/, /06:00$/])
  const previewed = await preview.getByRole('time').first().getAttribute('datetime')
  await form.getByRole('button', { name: 'Create', exact: true }).click()

  const item = scheduleItem(page, 'Mornings')
  await expect(item).toContainText('Monday to Friday at 06:00 in Asia/Jakarta')
  await expect(item).toContainText('Uses the permission ofQuinn Engineer')
  // The server came to the same time as the preview.
  const [schedule] = await (
    await adminApi.get(`/api/v1/projects/${stage.project.id}/scheduled-runs`)
  ).json()
  expect(new Date(schedule.nextRunAt)).toEqual(new Date(previewed ?? ''))

  await item.getByRole('switch').click()
  await expect(item).toContainText('None while it is switched off')
  await page.reload()
  await expect(item.getByRole('switch')).not.toBeChecked()
  await item.getByRole('switch').click()
  await expect(item.getByRole('time')).toContainText('06:00')
})

test('explains an expression that the server refuses', async ({ adminApi, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment)
  await createScheduledRun(adminApi, preset, { name: 'Weekly' })
  const page = await signIn('qa_engineer', `${stage.path}/schedules`)

  await chooseAction(page, 'Weekly', 'Edit')
  const form = page.getByRole('dialog', { name: 'Edit Weekly' })
  await expect(form).toContainText(
    'Its Test Runs use the permission of Administrator. Saving makes the next ones yours: they use your permission, and only you can control them.',
  )
  await form.getByLabel('When').fill('@daily')
  await expect(form.getByRole('region', { name: 'Next times' })).toContainText('Enter five fields')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(form).toContainText('Expected five fields')
  await form.getByLabel('When').fill('0 6 * * 1')
  await form.getByRole('button', { name: 'Save' }).click()
  await expect(scheduleItem(page, 'Weekly')).toContainText('Every Monday at 06:00')
  await expect(scheduleItem(page, 'Weekly')).toContainText('Uses the permission ofQuinn Engineer')
})

test('runs when it is due, skips a time meanwhile and reports the failure', async ({
  adminApi,
  receiver,
  signIn,
  stack,
}) => {
  test.setTimeout(3 * dispatchTimeout)
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const paying = { title: 'pays by card', line: 9 }
  await stage.script([
    testsFound(1),
    testStarted(paying),
    stage.waitFor('over'),
    testEnded({ ...paying, error: 'Error: the total is wrong' }, 'failed'),
  ])
  const preset = await createRunPreset(adminApi, stage.environment, {
    name: 'Regression',
    mode: 'ui_live',
    tags: [stage.tag],
  })
  const schedule = await createScheduledRun(adminApi, preset, { name: 'Every night' })
  const page = await signIn('qa_engineer', `${stage.path}/schedules`)
  const answers = recordApiResponses(page)
  const item = scheduleItem(page, 'Every night')

  await chooseAction(page, 'Every night', 'Add failure webhook')
  const form = page.getByRole('dialog', { name: 'Add failure webhook' })
  await form.getByRole('radio', { name: 'Other' }).check()
  await form.getByLabel('URL').fill(`${receiver.origin}/qa?key=url-secret`)
  await form.getByRole('button', { name: 'Add header' }).click()
  await form.getByLabel('Name of header 1').fill('X-Alert-Token')
  await form.getByLabel('Value of header 1').fill('header-secret')
  await form.getByRole('button', { name: 'Save webhook' }).click()
  await expect(item).toContainText('Headers: X-Alert-Token')

  await makeScheduledRunDue(stack.database, schedule.id)
  await expect(item).toContainText(/Queued|Running/, { timeout: dispatchTimeout })
  await makeScheduledRunDue(stack.database, schedule.id)
  await expect(item).toContainText('The previous Test Run of the schedule was still going on.', {
    timeout: dispatchTimeout,
  })

  await stage.signal('over')
  await expect(item).toContainText('Latest report delivered', { timeout: dispatchTimeout })
  expect(receiver.messages).toHaveLength(1)
  const [message] = receiver.messages
  expect(message?.url).toBe('/qa?key=url-secret')
  expect(message?.headers['x-alert-token']).toBe('header-secret')
  expect(message?.body).toContain('pays by card')

  await item.getByRole('link', { name: 'Last Test Run of Every night' }).click()
  const details = page.getByRole('complementary', { name: 'Details' })
  await expect(page.getByRole('main')).toContainText('on schedule for Administrator')
  // Nobody watches, so it runs in the background and records everything.
  await expect(details.getByText('Browser', { exact: true })).toBeVisible()
  await expect(details).toContainText('Traces always, videos always, screenshots always')
  expect(message?.body).toContain(new URL(page.url()).pathname)
  await details.getByRole('link', { name: 'Every night' }).click()
  await expect(page.getByRole('row').filter({ hasText: 'Every night' })).toHaveCount(1)

  const everything = (await answers()).join('\n')
  expect(everything).toContain('X-Alert-Token')
  expect(everything).not.toMatch(/url-secret|header-secret/)
})

test('reports a time without a Test Run, and says why', async ({
  adminApi,
  receiver,
  signIn,
  stack,
}) => {
  test.setTimeout(2 * dispatchTimeout)
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment)
  const schedule = await createScheduledRun(adminApi, preset, {
    name: 'Every night',
    webhook: { kind: 'generic', url: `${receiver.origin}/qa` },
  })
  const { projectId, id } = stage.environment
  const deleted = await adminApi.delete(`/api/v1/projects/${projectId}/target-environments/${id}`)
  expect(deleted.ok(), await deleted.text()).toBe(true)
  await makeScheduledRunDue(stack.database, schedule.id)

  const page = await signIn('qa_engineer', `${stage.path}/schedules`)
  const report = scheduleItem(page, 'Every night').getByRole('definition').last()
  await expect(report).toContainText('Latest report delivered', { timeout: dispatchTimeout })
  await expect(report).toContainText(/Target Environment .* deleted/)
  await expect(report.getByRole('link')).toHaveCount(0)
})

test('replaces and removes a failure webhook', async ({ adminApi, receiver, signIn, stack }) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment)
  await createScheduledRun(adminApi, preset, {
    name: 'Nightly',
    webhook: {
      kind: 'generic',
      url: `${receiver.origin}/old`,
      headers: [{ name: 'X-Old', value: 'old-secret' }],
    },
  })
  const page = await signIn('qa_engineer', `${stage.path}/schedules`)
  const item = scheduleItem(page, 'Nightly')

  await chooseAction(page, 'Nightly', 'Replace failure webhook')
  const form = page.getByRole('dialog', { name: 'Replace failure webhook' })
  await expect(form.getByLabel('URL')).toHaveValue('')
  await expect(form.getByLabel('Value of header 1')).toHaveValue('')
  await form.getByRole('button', { name: 'Remove header 1' }).click()
  await form.getByRole('radio', { name: 'Slack' }).check()
  await form.getByLabel('URL').fill('ftp://hooks.example.com')
  await form.getByRole('button', { name: 'Save webhook' }).click()
  await expect(form.getByRole('alert')).toContainText('Some fields need attention')
  await form.getByLabel('URL').fill(`${receiver.origin}/slack`)
  await form.getByRole('button', { name: 'Save webhook' }).click()
  await expect(item).toContainText('Failures go to Slack')
  await expect(item).not.toContainText('X-Old')

  await chooseAction(page, 'Nightly', 'Remove failure webhook')
  await page.getByRole('dialog').getByRole('button', { name: 'Remove webhook' }).click()
  await expect(item).toContainText('Failure webhookNone')
})

test('shows Scheduled Runs to a viewer without their webhook or any way to change them', async ({
  adminApi,
  receiver,
  signIn,
  stack,
}) => {
  const stage = await createTestRunStage(adminApi, stack.runnerDirectory)
  const preset = await createRunPreset(adminApi, stage.environment, { name: 'Smoke' })
  await createScheduledRun(adminApi, preset, {
    name: 'Nightly',
    webhook: { kind: 'discord', url: `${receiver.origin}/hook` },
  })
  const page = await signIn('viewer', `${stage.path}/schedules`)
  const item = scheduleItem(page, 'Nightly')

  await expect(item).toContainText('Failures are reported')
  await expect(item).not.toContainText('Discord')
  await expect(item.getByRole('switch')).toBeDisabled()
  await expect(page.getByRole('button', { name: 'New Scheduled Run' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Actions for Nightly' }).click()
  await expect(page.getByRole('menuitem')).toHaveText(['Show its Test Runs'])
})
