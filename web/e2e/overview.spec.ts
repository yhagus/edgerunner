import type { APIRequestContext } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

/**
 * #52's payment example: PAY-003 works in 1.0 and 1.1 and fails in 1.2. The
 * Shop line, which runs in parallel, agrees it too.
 */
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

  async function createCheckedReview(
    data: { name: string; deliverySequence?: string; deliveryOrder: number },
    result?: 'met' | 'failed',
  ) {
    const created = await api.post(`${base}/acceptance-reviews`, {
      data: { ...data, requirementIds: [requirementId] },
    })
    const { id, draftVersion } = await created.json()
    const review = `${base}/acceptance-reviews/${id}`
    const confirmedScope = await api.post(`${review}/confirm`, { data: { draftVersion } })
    expect(confirmedScope.status(), await confirmedScope.text()).toBe(200)
    if (!result) return
    const scope = await (await api.get(`${review}/verification`)).json()
    const attempt = await api.post(`${review}/verification-attempts`, {
      data: {
        agreementRevision: 1,
        requirementId,
        criterionId: scope.requirements[0].criteria[0].criterionId,
        result,
        observer: 'Dana Ruiz',
        observedOn: '2026-01-05',
        observation: `The retry was ${result}`,
      },
    })
    const { id: attemptId } = await attempt.json()
    const confirmed = await api.post(`${review}/verification-attempts/confirm`, {
      data: { agreementRevision: 1, attemptIds: [attemptId] },
    })
    expect(confirmed.status(), await confirmed.text()).toBe(200)
  }

  await createCheckedReview({ name: 'Version 1.0', deliveryOrder: 1 }, 'met')
  await createCheckedReview({ name: 'Version 1.1', deliveryOrder: 2 }, 'met')
  await createCheckedReview({ name: 'Version 1.2', deliveryOrder: 3 }, 'failed')
  return { path: `/projects/${project.id}/user-acceptance/overview`, createCheckedReview }
}

test('counts a requirement once, with earlier and parallel deliveries on choice', async ({
  adminApi,
  signIn,
}) => {
  const { path, createCheckedReview } = await createPaymentDeliveries(adminApi)
  const page = await signIn('viewer', path)

  const combined = page.getByRole('region', { name: 'Combined figures' })
  const payments = combined.getByRole('row', { name: /Payments/ })
  await expect(payments.getByRole('cell').nth(2)).toHaveText('0 of 1 (0%)')
  await expect(combined).toContainText('once, from Version 1.2 (Main, 3)')

  await page.getByRole('checkbox', { name: 'Compare Version 1.1' }).click()
  await expect(payments.getByRole('cell').nth(2)).toHaveText('1 of 1 (100%)')
  await expect(combined).toContainText('once, from Version 1.1 (Main, 2)')

  await page.getByRole('button', { name: 'Show the latest deliveries' }).click()
  await expect(payments.getByRole('cell').nth(2)).toHaveText('0 of 1 (0%)')

  await createCheckedReview({ name: 'Shop 1.0', deliverySequence: 'Shop', deliveryOrder: 1 })
  await page.reload()
  await expect(
    combined.getByRole('list', { name: 'Requirements to choose a delivery for' }),
  ).toContainText('PAY-003 Retry a payment: Version 1.2 (Main, 3), Shop 1.0 (Shop, 1)')
  await expect(
    page.getByRole('region', { name: 'Main delivery line, through Delivery Order 3' }),
  ).toContainText('once, from Version 1.2 (Main, 3)')

  await page.getByRole('checkbox', { name: 'Compare Shop 1.0' }).click()
  await expect(combined).toContainText('once, from Shop 1.0 (Shop, 1)')
})

test('says when no delivery has an Agreed Scope', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  await adminApi.post(`/api/v1/projects/${project.id}/acceptance-reviews`, {
    data: { name: 'Empty release', deliveryOrder: 1 },
  })

  const page = await signIn('viewer', `/projects/${project.id}/user-acceptance/overview`)

  await expect(page.getByRole('region', { name: 'Combined figures' })).toContainText(
    'No scope has been agreed',
  )
  await expect(page.getByRole('checkbox', { name: 'Compare Empty release' })).toBeDisabled()
})
