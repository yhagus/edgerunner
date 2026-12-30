import { createVerifiedReview } from './support/acceptance-reports'
import { changeDatabase } from './support/database'
import { dispatchTimeout } from './support/scheduled-runs'
import { expect, test } from './support/test'

test('schedules report drafts, resumes one, and switches the schedule off', async ({
  adminApi,
  signIn,
  stack,
}) => {
  test.setTimeout(3 * dispatchTimeout)
  const { project } = await createVerifiedReview(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}/user-acceptance/reports`)

  await page.getByRole('link', { name: 'Report schedules' }).click()
  await page.getByRole('button', { name: 'New Report Schedule' }).click()
  const form = page.getByRole('dialog', { name: 'New Report Schedule' })
  await form.getByRole('combobox', { name: 'Acceptance Review' }).click()
  await page.getByRole('option', { name: 'Spring release' }).click()
  await form.getByRole('combobox', { name: 'Audience' }).click()
  await page.getByRole('option', { name: 'Detailed Verification' }).click()
  await form.getByRole('button', { name: 'Every month' }).click()
  await form.getByRole('button', { name: 'Time zone' }).click()
  await page.getByPlaceholder('Find a time zone').fill('Jakarta')
  await page.getByRole('option', { name: 'Asia/Jakarta' }).click()
  await expect(form.getByRole('region', { name: 'Next times' })).toContainText(
    'On day 1 of every month at 06:00',
  )
  await form.getByRole('button', { name: 'Create', exact: true }).click()

  const item = page
    .getByRole('list', { name: 'Report schedules' })
    .getByRole('listitem', { name: 'Spring release — Detailed Verification' })
  await expect(item).toContainText('On day 1 of every month at 06:00 in Asia/Jakarta')
  await expect(item).toContainText('Prepared forQuinn Engineer')
  await expect(item).toContainText('None yet')

  const made = await changeDatabase(
    stack.database,
    `UPDATE report_schedules SET next_run_at = now() WHERE project_id = '${project.id}'`,
  )
  expect(made).toBe('UPDATE 1')

  const latest = item.getByRole('link', { name: 'Open the latest draft' })
  await expect(latest).toBeVisible({ timeout: dispatchTimeout })
  await latest.click()
  await expect(page.getByText('Prepared on schedule')).toBeVisible()
  await page.getByRole('textbox', { name: 'Summary' }).fill('Invoicing is on track.')
  await page.getByRole('button', { name: 'Save draft' }).click()
  await expect(page.getByText('Saved the draft', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'All reports' }).click()
  await page.getByRole('link', { name: 'Report schedules' }).click()
  await latest.click()
  await expect(page.getByRole('textbox', { name: 'Summary' })).toHaveValue('Invoicing is on track.')
  await page.goBack()

  await item.getByRole('switch').click()
  await expect(item).toContainText('None while it is switched off')
  await page.reload()
  await expect(item.getByRole('switch')).not.toBeChecked()

  await item.getByRole('button', { name: /^Actions for/ }).click()
  await page.getByRole('menuitem', { name: 'Delete' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Delete' }).click()
  await expect(page.getByText('No report schedules yet')).toBeVisible()
})

test('lets a viewer read the schedules but not change them', async ({ adminApi, signIn }) => {
  const { project, reviewId } = await createVerifiedReview(adminApi)
  const created = await adminApi.post(`/api/v1/projects/${project.id}/report-schedules`, {
    data: { reviewId, cron: '0 6 * * 1', timeZone: 'UTC' },
  })
  expect(created.status(), await created.text()).toBe(201)

  const page = await signIn('viewer', `/projects/${project.id}/user-acceptance/reports/schedules`)

  await expect(page.getByRole('switch')).toBeDisabled()
  await expect(page.getByRole('button', { name: 'New Report Schedule' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: /^Actions for/ })).toHaveCount(0)
})
