import type { APIRequestContext, Locator, Page } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

/** #52's payment example: retries worked in 1.0, and 1.1 delivers them again. */
async function createPaymentDeliveries(api: APIRequestContext) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const area = await api.post(`${base}/business-areas`, { data: { name: 'Payments' } })
  const { id: businessAreaId } = await area.json()
  const requirement = await api.post(`${base}/business-requirements`, {
    data: {
      businessAreaId,
      reference: 'PAY-003',
      title: 'Retry a payment',
      priority: 'essential',
      criteria: [{ text: 'A retried payment charges once', mandatory: true }],
    },
  })
  const { id: requirementId } = await requirement.json()

  async function createConfirmedReview(name: string, deliveryOrder: number) {
    const created = await api.post(`${base}/acceptance-reviews`, {
      data: { name, deliveryOrder, requirementIds: [requirementId] },
    })
    const { id, draftVersion } = await created.json()
    const review = `${base}/acceptance-reviews/${id}`
    const confirmed = await api.post(`${review}/confirm`, { data: { draftVersion } })
    expect(confirmed.status(), await confirmed.text()).toBe(200)
    return { id, review }
  }

  const first = await createConfirmedReview('Version 1.0', 1)
  const scope = await (await api.get(`${first.review}/verification`)).json()
  const attempt = await api.post(`${first.review}/verification-attempts`, {
    data: {
      agreementRevision: 1,
      requirementId,
      criterionId: scope.requirements[0].criteria[0].criterionId,
      result: 'met',
      observer: 'Dana Ruiz',
      observedOn: '2026-01-05',
      observation: 'One charge after a retry',
    },
  })
  const { id: attemptId } = await attempt.json()
  const confirmed = await api.post(`${first.review}/verification-attempts/confirm`, {
    data: { agreementRevision: 1, attemptIds: [attemptId] },
  })
  expect(confirmed.status(), await confirmed.text()).toBe(200)

  const second = await createConfirmedReview('Version 1.1', 2)
  return { path: `/projects/${project.id}/user-acceptance/reviews/${second.id}` }
}

async function confirmCheck(
  page: Page,
  card: Locator,
  { number, result, impact }: { number: number; result: 'Met' | 'Failed'; impact?: string },
) {
  await card.getByRole('button', { name: 'Record check' }).click()
  const dialog = page.getByRole('dialog', { name: 'Record a check' })
  await dialog.getByRole('radio', { name: result }).click()
  await dialog.getByLabel('Observed by').fill('Sam Lee')
  await dialog.getByLabel('Observation').fill(`Check ${number}: ${result}`)
  if (impact) await dialog.getByLabel('Business impact').fill(impact)
  await dialog.getByRole('button', { name: 'Save check' }).click()
  await expect(dialog).toBeHidden()
  await card
    .getByRole('listitem', { name: `Check ${number}` })
    .getByRole('button', { name: 'Confirm result' })
    .click()
}

test('records a Regression, its recovery and the recurrence', async ({ adminApi, signIn }) => {
  // Three checks, each followed by a look at both tabs.
  test.slow()
  const { path } = await createPaymentDeliveries(adminApi)
  const page = await signIn('qa_engineer', `${path}?tab=verification`)
  const card = page.getByRole('article', { name: 'Retry a payment' })
  const header = card.locator('header')
  const regressions = page.getByRole('region', { name: 'Regressions and failures' })
  const readiness = page.getByRole('region', { name: 'Business Readiness' })
  const measure = (label: string) =>
    regressions.getByRole('term').filter({ hasText: label }).locator('xpath=..')

  await confirmCheck(page, card, {
    number: 1,
    result: 'Failed',
    impact: 'Customers can be charged twice',
  })
  await expect(header.getByText('Changes required')).toBeVisible()
  await expect(header.getByText('Previously working')).toBeVisible()
  await expect(header.getByText('Customers can be charged twice')).toBeVisible()

  await page.getByRole('tab', { name: 'Progress' }).click()
  await expect(readiness.getByText('Not ready')).toBeVisible()
  await expect(measure('Outstanding')).toContainText('PAY-003 Retry a payment')
  await expect(measure('Affected Essential')).toContainText('1')
  await expect(measure('Recurring')).toContainText('0')

  await page.getByRole('tab', { name: 'Verification' }).click()
  await confirmCheck(page, card, { number: 2, result: 'Met' })
  await expect(header.getByText('Restored')).toBeVisible()
  await expect(header.getByText('Meets expectations')).toBeVisible()

  await confirmCheck(page, card, { number: 3, result: 'Failed' })
  await expect(header.getByText('Recurring issue')).toBeVisible()

  await page.getByRole('tab', { name: 'Progress' }).click()
  await expect(readiness.getByText('Not ready')).toBeVisible()
  await expect(measure('Recurring')).toContainText('PAY-003 Retry a payment')
  await regressions.getByRole('button', { name: /Failure history of PAY-003/ }).click()
  const first = regressions.getByRole('listitem', { name: 'Occurrence 1' })
  await expect(first).toContainText('Last worked on 2026-01-05 in Version 1.0')
  await expect(first).toContainText('Customers can be charged twice')
  await expect(first).toContainText('Check 2: Met')
  const second = regressions.getByRole('listitem', { name: 'Occurrence 2' })
  await expect(second).toContainText('Check 3: Failed')
  await expect(second).toContainText('No recovery is confirmed.')
})
