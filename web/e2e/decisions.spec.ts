import type { APIRequestContext, Page } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

/** A confirmed review with a requirement for Finance and one for Operations. */
async function createConfirmedReview(api: APIRequestContext) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const requirementIds: string[] = []
  for (const [name, reference] of [
    ['Finance', 'FIN-1'],
    ['Operations', 'OPS-1'],
  ]) {
    const area = await api.post(`${base}/business-areas`, { data: { name } })
    const requirement = await api.post(`${base}/business-requirements`, {
      data: {
        businessAreaId: (await area.json()).id,
        reference,
        title: `${name} works`,
        priority: 'essential',
        criteria: [{ text: `${name} works`, mandatory: true }],
      },
    })
    requirementIds.push((await requirement.json()).id)
  }
  const created = await api.post(`${base}/acceptance-reviews`, {
    data: { name: 'Spring release', deliveryOrder: 1, requirementIds },
  })
  const { id, draftVersion } = await created.json()
  const confirmed = await api.post(`${base}/acceptance-reviews/${id}/confirm`, {
    data: { draftVersion },
  })
  expect(confirmed.status(), await confirmed.text()).toBe(200)
  return { path: `/projects/${project.id}/user-acceptance/reviews/${id}` }
}

async function assignDecisionMaker(page: Page, person: string, area: string) {
  await page.getByRole('button', { name: 'Assign responsibility' }).click()
  const dialog = page.getByRole('dialog', { name: 'Assign responsibility' })
  await dialog.getByLabel('Person').fill(person)
  await dialog.getByRole('radio', { name: 'Decision Maker (mandatory)' }).click()
  await dialog.getByLabel('Covers').click()
  await page.getByRole('option', { name: area }).click()
  await dialog.getByRole('button', { name: 'Save responsibility' }).click()
  await expect(dialog).toBeHidden()
}

test('records Finance and Operations responding independently', async ({ adminApi, signIn }) => {
  // A journey across several dialogs.
  test.slow()
  const { path } = await createConfirmedReview(adminApi)
  const page = await signIn('admin', `${path}?tab=decisions`)
  const overall = page.getByRole('region', { name: 'Overall Decision' })
  await expect(overall.getByText('Awaiting outstanding decisions')).toBeVisible()
  await expect(overall).toContainText('No mandatory Decision Maker for: Finance, Operations')

  await assignDecisionMaker(page, 'Fiona Ledger', 'Finance')
  await assignDecisionMaker(page, 'Oscar Floor', 'Operations')

  await page.getByRole('button', { name: 'Record decision of Fiona Ledger, Finance' }).click()
  const finance = page.getByRole('dialog', {
    name: 'Record decision of Fiona Ledger',
  })
  await finance.getByRole('radio', { name: 'Accepted with conditions' }).click()
  await finance.getByLabel('Evidence').fill('Email of the finance lead')
  await finance.getByRole('button', { name: 'Save decision' }).click()
  await expect(finance.getByText('Say what was committed')).toBeVisible()
  await finance.getByLabel('Commitment').fill('Fix the rounding')
  await finance.getByLabel('Owner').fill('Dana Ruiz')
  await finance.getByLabel('Due date').fill('2099-01-15')
  await finance.getByRole('button', { name: 'Save decision' }).click()
  await expect(finance).toBeHidden()

  await expect(overall.getByText('Awaiting outstanding decisions')).toBeVisible()
  await expect(overall).toContainText('Awaiting Oscar Floor (Operations)')

  await page.getByRole('button', { name: 'Record decision of Oscar Floor, Operations' }).click()
  const operations = page.getByRole('dialog', {
    name: 'Record decision of Oscar Floor',
  })
  await operations.getByRole('radio', { name: 'Accepted', exact: true }).click()
  await operations.getByLabel('Evidence').fill('Minutes of the steering meeting')
  await operations.getByRole('button', { name: 'Save decision' }).click()
  await expect(operations).toBeHidden()

  await expect(overall.getByText('Accepted with conditions')).toBeVisible()
  const responses = page.getByRole('list', { name: 'Documented responses' })
  await expect(responses).toContainText('Fix the rounding (owner Dana Ruiz, due 2099-01-15)')
  await expect(responses).toContainText('Minutes of the steering meeting')

  // A later response supersedes the earlier one, which stays listed.
  await page.getByRole('button', { name: 'Record decision of Oscar Floor, Operations' }).click()
  await operations.getByRole('radio', { name: 'Changes required' }).click()
  await operations.getByLabel('Evidence').fill('The warehouse found a defect')
  await operations.getByRole('button', { name: 'Save decision' }).click()
  await expect(operations).toBeHidden()
  await expect(overall.getByText('Changes required')).toBeVisible()
  await expect(responses.getByText('Superseded')).toBeVisible()
  await expect(responses).toContainText('Fix the rounding')
})

test('shows a viewer the decisions without controls', async ({ adminApi, signIn }) => {
  const { path } = await createConfirmedReview(adminApi)

  const page = await signIn('viewer', `${path}?tab=decisions`)

  await expect(page.getByText('Nobody has a responsibility yet.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Assign responsibility' })).toBeHidden()
})
