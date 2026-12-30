import type { APIRequestContext } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

/** A review with an agreed Essential and Desirable requirement, nothing checked. */
async function createConfirmedReview(api: APIRequestContext) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const area = await api.post(`${base}/business-areas`, {
    data: { name: 'Billing' },
  })
  const { id: businessAreaId } = await area.json()
  const requirementIds: string[] = []
  for (const [reference, title, priority] of [
    ['FIN-7', 'Issue invoices', 'essential'],
    ['FIN-8', 'Brand invoices', 'desirable'],
  ]) {
    const requirement = await api.post(`${base}/business-requirements`, {
      data: {
        businessAreaId,
        reference,
        title,
        priority,
        criteria: [{ text: `${title} works`, mandatory: true }],
      },
    })
    requirementIds.push((await requirement.json()).id)
  }
  const created = await api.post(`${base}/acceptance-reviews`, {
    data: { name: 'Spring release', deliveryOrder: 1, requirementIds },
  })
  const { id, draftVersion } = await created.json()
  const review = `${base}/acceptance-reviews/${id}`
  const confirmed = await api.post(`${review}/confirm`, {
    data: { draftVersion },
  })
  expect(confirmed.status(), await confirmed.text()).toBe(200)
  return { path: `/projects/${project.id}/user-acceptance/reviews/${id}` }
}

test('recalculates the measures when QA confirms and then withdraws a success', async ({
  adminApi,
  signIn,
}) => {
  // A journey across two tabs and three dialogs.
  test.slow()
  const { path } = await createConfirmedReview(adminApi)
  const page = await signIn('qa_engineer', `${path}?tab=progress`)

  const readiness = page.getByRole('region', { name: 'Business Readiness' })
  await expect(readiness.getByText('Insufficient evidence')).toBeVisible()
  const billing = page.getByRole('row', { name: /Billing/ })
  await expect(billing.getByRole('cell').nth(2)).toHaveText('0 of 2 (0%)')

  await page.getByRole('tab', { name: 'Verification' }).click()
  const card = page.getByRole('article', { name: 'Issue invoices' })
  await card.getByRole('button', { name: 'Record check' }).click()
  const check = page.getByRole('dialog')
  await check.getByRole('radio', { name: 'Met' }).click()
  await check.getByLabel('Observed by').fill('Dana Ruiz')
  await check.getByLabel('Observation').fill('The invoice arrived')
  await check.getByRole('button', { name: 'Save check' }).click()
  await expect(check).toBeHidden()
  await card.getByRole('button', { name: 'Confirm result' }).click()
  await expect(card.getByText('Meets expectations')).toBeVisible()

  await page.getByRole('tab', { name: 'Progress' }).click()
  await expect(billing.getByRole('cell').nth(2)).toHaveText('1 of 2 (50%)')
  await expect(readiness.getByText('Ready with conditions')).toBeVisible()

  await page.getByRole('tab', { name: 'Verification' }).click()
  await card.getByRole('button', { name: 'Require Reverification' }).click()
  const withdrawal = page.getByRole('dialog', {
    name: 'Require Reverification',
  })
  await withdrawal.getByLabel('Why the evidence no longer applies').fill('The server was replaced')
  await withdrawal.getByRole('button', { name: 'Withdraw evidence' }).click()
  await expect(withdrawal).toBeHidden()
  await expect(card.getByRole('list', { name: 'Reverifications' })).toContainText(
    'The server was replaced',
  )

  await page.getByRole('tab', { name: 'Progress' }).click()
  await expect(billing.getByRole('cell').nth(1)).toHaveText('0 of 2 (0%)')
  await expect(billing.getByRole('cell').nth(2)).toHaveText('0 of 2 (0%)')
  await expect(readiness.getByRole('alert')).toContainText('An Essential capability')
  const history = page.getByRole('list', { name: 'Measurements' })
  await expect(history).toContainText('FIN-7 Reverification required: The server was replaced')
  await expect(history).toContainText('FIN-7 left Requirements Met')

  await page.getByRole('button', { name: 'Record recommendation' }).click()
  const advice = page.getByRole('dialog', { name: 'Record QA recommendation' })
  await advice.getByRole('radio', { name: 'Ready', exact: true }).click()
  await advice.getByLabel('Reasons and risks').fill('Invoicing needs a fresh check')
  await advice.getByLabel('Next actions').fill('Check FIN-7 again')
  await advice.getByRole('button', { name: 'Save recommendation' }).click()
  await expect(advice.getByText('Cannot be ready while evidence is missing')).toBeVisible()
  await advice.getByRole('radio', { name: 'Insufficient evidence' }).click()
  await advice.getByRole('button', { name: 'Save recommendation' }).click()
  await expect(advice).toBeHidden()
  const recommendations = page.getByRole('list', { name: 'Recommendations' })
  await expect(recommendations).toContainText('Invoicing needs a fresh check')
  await expect(recommendations).toContainText('Check FIN-7 again')
})

test('shows an empty state for a draft', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const created = await adminApi.post(`/api/v1/projects/${project.id}/acceptance-reviews`, {
    data: { name: 'Empty release', deliveryOrder: 1 },
  })
  const { id } = await created.json()

  const page = await signIn(
    'viewer',
    `/projects/${project.id}/user-acceptance/reviews/${id}?tab=progress`,
  )

  await expect(page.getByText('No scope has been agreed')).toBeVisible()
})
