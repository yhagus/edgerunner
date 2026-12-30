import type { APIRequestContext } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

/** A requirement with one mandatory criterion, in the library of a new project. */
async function createRequirement(api: APIRequestContext) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const area = await api.post(`${base}/business-areas`, { data: { name: 'Billing' } })
  const { id: businessAreaId } = await area.json()
  const requirement = await api.post(`${base}/business-requirements`, {
    data: {
      businessAreaId,
      reference: 'FIN-7',
      title: 'Issue invoices',
      priority: 'essential',
      criteria: [{ text: 'An invoice is emailed', mandatory: true }],
    },
  })
  const { id: requirementId } = await requirement.json()
  return { project, base, requirementId }
}

async function createConfirmedReview(
  api: APIRequestContext,
  { base, requirementId }: { base: string; requirementId: string },
  name: string,
  deliveryOrder: number,
) {
  const created = await api.post(`${base}/acceptance-reviews`, {
    data: { name, deliveryOrder, requirementIds: [requirementId] },
  })
  const { id, draftVersion } = await created.json()
  const review = `${base}/acceptance-reviews/${id}`
  const confirmed = await api.post(`${review}/confirm`, { data: { draftVersion } })
  expect(confirmed.status(), await confirmed.text()).toBe(200)
  return { id, review }
}

test('records a partial delivery, a manual check and its correction', async ({
  adminApi,
  signIn,
}) => {
  const library = await createRequirement(adminApi)
  const { id } = await createConfirmedReview(adminApi, library, 'Spring release', 1)
  const path = `/projects/${library.project.id}/user-acceptance/reviews/${id}`
  const page = await signIn('qa_engineer', `${path}?tab=verification`)
  const card = page.getByRole('article', { name: 'Issue invoices' })
  await expect(card.getByText('Awaiting verification').first()).toBeVisible()

  await card.getByRole('button', { name: 'Record delivery' }).click()
  const delivery = page.getByRole('dialog', { name: 'Record delivery' })
  await delivery.getByRole('radio', { name: 'Partially delivered' }).click()
  await delivery.getByLabel('Delivery Representative').fill('Dana Ruiz')
  await delivery.getByRole('button', { name: 'Save delivery' }).click()
  await expect(delivery).toBeHidden()
  await expect(card.getByText('reported by Dana Ruiz')).toBeVisible()

  await card.getByRole('button', { name: 'Record check' }).click()
  const record = page.getByRole('dialog', { name: 'Record a check' })
  await record.getByRole('radio', { name: 'Failed' }).click()
  await record.getByLabel('Observed by').fill('Sam Lee')
  await record.getByLabel('Observation').fill('No email arrived')
  await record.locator('input[type="file"]').setInputFiles({
    name: 'inbox.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('empty inbox'),
  })
  await record.getByRole('button', { name: 'Save check' }).click()
  await expect(record).toBeHidden()

  const first = card.getByRole('listitem', { name: 'Check 1' })
  await expect(first.getByText('Not confirmed')).toBeVisible()
  await expect(card.getByText('In review').first()).toBeVisible()
  const download = page.waitForEvent('download')
  await first.getByRole('button', { name: 'Download inbox.txt' }).click()
  expect((await download).suggestedFilename()).toBe('inbox.txt')

  await first.getByRole('button', { name: 'Confirm result' }).click()
  await expect(card.getByText('Changes required')).toBeVisible()

  await first.getByRole('button', { name: 'Correct' }).click()
  const correct = page.getByRole('dialog', { name: 'Correct a check' })
  await correct.getByRole('radio', { name: 'Met' }).click()
  await correct.getByLabel('Observation').fill('The email was in the spam folder')
  await correct.getByRole('button', { name: 'Save check' }).click()
  await expect(correct).toBeHidden()

  const second = card.getByRole('listitem', { name: 'Check 2' })
  await second.getByRole('checkbox').click()
  await page.getByRole('button', { name: 'Confirm selected (1)' }).click()
  await page
    .getByRole('dialog', { name: 'Confirm the selected results?' })
    .getByRole('button', { name: 'Confirm results' })
    .click()
  await expect(card.getByText('Meets expectations')).toBeVisible()
  await expect(first.getByText('Corrected', { exact: true })).toBeVisible()
  await expect(first.getByText('No email arrived')).toBeVisible()
})

test('counts a prior success only after it is reconfirmed, and lets a viewer only read', async ({
  adminApi,
  signIn,
}) => {
  const library = await createRequirement(adminApi)
  const spring = await createConfirmedReview(adminApi, library, 'Spring release', 1)
  const scope = await (await adminApi.get(`${spring.review}/verification`)).json()
  const attempt = await adminApi.post(`${spring.review}/verification-attempts`, {
    data: {
      agreementRevision: 1,
      requirementId: library.requirementId,
      criterionId: scope.requirements[0].criteria[0].criterionId,
      result: 'met',
      observer: 'Sam Lee',
      observedOn: '2026-01-05',
      observation: 'The invoice arrived',
    },
  })
  const { id: attemptId } = await attempt.json()
  const confirmed = await adminApi.post(`${spring.review}/verification-attempts/confirm`, {
    data: { agreementRevision: 1, attemptIds: [attemptId] },
  })
  expect(confirmed.status(), await confirmed.text()).toBe(200)
  const summer = await createConfirmedReview(adminApi, library, 'Summer release', 2)

  const path = `/projects/${library.project.id}/user-acceptance/reviews/${summer.id}?tab=verification`
  const viewer = await signIn('viewer', path)
  await expect(viewer.getByText('From Spring release')).toBeVisible()
  for (const name of ['Record delivery', 'Record check', 'Reconfirm']) {
    await expect(viewer.getByRole('button', { name })).toHaveCount(0)
  }

  const page = await signIn('qa_engineer', path)
  const card = page.getByRole('article', { name: 'Issue invoices' })
  await expect(card.getByText('Awaiting verification').first()).toBeVisible()
  await card.getByRole('button', { name: 'Reconfirm' }).click()
  const dialog = page.getByRole('dialog', { name: 'Reconfirm earlier evidence' })
  await dialog.getByLabel('Why it still applies').fill('Invoicing did not change')
  await dialog.getByRole('button', { name: 'Reconfirm evidence' }).click()
  await expect(dialog).toBeHidden()
  await expect(card.getByText('Meets expectations')).toBeVisible()
  await expect(card.getByText('Reconfirms earlier evidence')).toBeVisible()
})
