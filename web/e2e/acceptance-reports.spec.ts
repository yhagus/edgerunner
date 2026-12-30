import { createVerifiedReview } from './support/acceptance-reports'
import { createChatThread } from './support/chats'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

test('prepares both report types from chat and the list, and switches audiences', async ({
  adminApi,
  engineerApi,
  signIn,
}) => {
  const { project, reviewId } = await createVerifiedReview(adminApi)
  const environment = await createTargetEnvironment(adminApi, project.id, {
    name: 'dev',
    isDefault: true,
  })
  const thread = await createChatThread(engineerApi, environment, 'Release report')
  const focused = await engineerApi.put(
    `/api/v1/projects/${project.id}/chat-threads/${thread.id}/acceptance-focus`,
    { data: { reviewId } },
  )
  expect(focused.ok(), await focused.text()).toBe(true)
  const page = await signIn('qa_engineer', `/projects/${project.id}/chat/${thread.id}`)

  const focus = page.getByRole('region', { name: 'Acceptance focus' })
  await focus.getByRole('button', { name: 'Prepare Progress Report' }).click()
  const dialog = page.getByRole('dialog', { name: 'Prepare Progress Report' })
  await dialog.getByRole('button', { name: 'Prepare Progress Report' }).click()
  await expect(page.getByRole('textbox', { name: 'Prompt' })).toHaveValue(
    /suggest_report_explanations/,
  )
  await focus.getByRole('link', { name: 'Open Spring release — Progress Report' }).click()

  await page.getByRole('textbox', { name: 'Summary' }).fill('Invoicing works.')
  await page.getByRole('checkbox', { name: /FIN-1 Issue invoices/ }).click()
  await page.getByRole('button', { name: 'Save draft' }).click()
  await expect(page.getByText('Saved the draft', { exact: true })).toBeVisible()

  await page.getByRole('tab', { name: 'Preview' }).click()
  const report = page.getByRole('article')
  const figures = report.getByRole('region', { name: 'Scope and progress' })
  await expect(report.getByText('Invoicing works.')).toBeVisible()
  await expect(figures).toContainText('1 of 1 (100%)')
  await expect(report).toContainText('Filtered for this audience')
  await expect(report).toContainText('There is no earlier report to compare with')
  await expect(report.getByText('The invoice arrived')).toHaveCount(0)

  await page.getByRole('radio', { name: 'Detailed Verification' }).click()
  await expect(report.getByText('The invoice arrived')).toBeVisible()
  await expect(report).not.toContainText('Filtered for this audience')
  await expect(figures).toContainText('1 of 1 (100%)')

  await page.getByRole('link', { name: 'All reports' }).click()
  await page.getByRole('link', { name: 'Prepare Acceptance Report' }).click()
  await page.getByRole('combobox', { name: 'Acceptance Review' }).click()
  await page.getByRole('option', { name: 'Spring release' }).click()
  await page.getByRole('button', { name: 'Prepare Acceptance Report' }).click()

  await expect(page.getByRole('heading', { name: 'Acceptance Report draft' })).toBeVisible()
  await page.getByRole('tab', { name: 'Preview' }).click()
  await expect(page.getByRole('radio', { name: 'Business Acceptance' })).toBeChecked()
  // Nothing is issued and this is the first Acceptance Report, so nothing to count changes from.
  await expect(report).toContainText('There is no earlier report to compare with')
  await expect(report.getByRole('region', { name: 'Current readiness' })).toContainText('Ready')

  await page.getByRole('radio', { name: 'Executive Summary' }).click()
  await page.getByRole('button', { name: 'Use Executive Summary for this draft' }).click()
  await expect(page.getByText('for the Executive Summary audience')).toBeVisible()
})
