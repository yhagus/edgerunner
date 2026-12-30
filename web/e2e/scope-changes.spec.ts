import type { APIRequestContext } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

/** A review whose scope of one unmet requirement is agreed. */
async function createConfirmedReview(api: APIRequestContext) {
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
  const created = await api.post(`${base}/acceptance-reviews`, {
    data: { name: 'Spring release', deliveryOrder: 1, requirementIds: [requirementId] },
  })
  const { id, draftVersion } = await created.json()
  const review = `${base}/acceptance-reviews/${id}`
  const confirmed = await api.post(`${review}/confirm`, { data: { draftVersion } })
  expect(confirmed.status(), await confirmed.text()).toBe(200)
  return { project, id, requirementId, review }
}

const proposal = {
  agreementRevision: 1,
  reason: 'Invoicing moves to the next release',
  representative: 'Dana Ruiz',
  responsiblePeople: ['Sam Lee'],
  raisedOn: '2026-01-05',
}

test('keeps a requirement proposed for removal in scope until it is approved', async ({
  adminApi,
  signIn,
}) => {
  const { project, id } = await createConfirmedReview(adminApi)
  const path = `/projects/${project.id}/user-acceptance/reviews/${id}`
  const page = await signIn('qa_engineer', path)

  await page.getByRole('link', { name: 'Propose change' }).click()
  await page.getByLabel('Reason').fill(proposal.reason)
  await page.getByLabel('Business representative').fill(proposal.representative)
  await page.getByLabel('Responsible people').fill('Sam Lee')
  await page.getByRole('combobox', { name: 'Change to FIN-7' }).click()
  await page.getByRole('option', { name: 'Remove' }).click()
  await page.getByRole('button', { name: 'Propose change' }).click()

  const change = page.getByRole('article', { name: 'Scope Change 1' })
  await expect(change.getByText('Pending approval')).toBeVisible()
  await expect(change.getByText('Removal')).toBeVisible()

  await page.getByRole('tab', { name: 'Agreed Scope' }).click()
  await expect(page.getByRole('heading', { name: 'Issue invoices' })).toBeVisible()
  await expect(page.getByText('Scope Changes pending approval: 1')).toBeVisible()

  await page.getByRole('tab', { name: 'Scope changes' }).click()
  await change.getByRole('button', { name: 'Record decision' }).click()
  const dialog = page.getByRole('dialog', { name: 'Record the decision' })
  await dialog.getByRole('radio', { name: 'Approved' }).click()
  await dialog.getByLabel('Evidence').fill('Email of 6 January')
  await dialog.getByRole('button', { name: 'Record decision' }).click()
  await expect(dialog).toBeHidden()
  await expect(change.getByText('Approved', { exact: true })).toBeVisible()
  await expect(change.getByText('Email of 6 January')).toBeVisible()

  await page.getByRole('tab', { name: 'Agreed Scope' }).click()
  await expect(page.getByText('No requirements are in scope yet.')).toBeVisible()
  await page.getByRole('tab', { name: 'Revisions' }).click()
  await page.getByRole('button', { name: 'Revision 1, original' }).click()
  await expect(page.getByRole('heading', { name: 'Issue invoices' })).toBeVisible()
})

test('replaces an outdated proposal and keeps the one it replaced', async ({
  adminApi,
  signIn,
}) => {
  const { project, id, requirementId, review } = await createConfirmedReview(adminApi)
  const stale = await adminApi.post(`${review}/scope-changes`, {
    data: { ...proposal, removals: [requirementId] },
  })
  expect(stale.status(), await stale.text()).toBe(201)
  const rival = await adminApi.post(`${review}/scope-changes`, {
    data: {
      ...proposal,
      revisions: [
        {
          requirementId,
          title: 'Send invoices',
          description: '',
          priority: 'essential',
          criteria: [{ text: 'An invoice is sent', mandatory: true }],
        },
      ],
    },
  })
  const { id: rivalId } = await rival.json()
  const approved = await adminApi.post(`${review}/scope-changes/${rivalId}/decision`, {
    data: { outcome: 'approved', evidence: 'Minutes', decidedOn: '2026-01-06' },
  })
  expect(approved.status(), await approved.text()).toBe(200)

  const path = `/projects/${project.id}/user-acceptance/reviews/${id}?tab=changes`
  const page = await signIn('qa_engineer', path)
  const first = page.getByRole('article', { name: 'Scope Change 1' })
  await expect(first.getByText('Outdated')).toBeVisible()
  await first.getByRole('button', { name: 'Record decision' }).click()
  const dialog = page.getByRole('dialog', { name: 'Record the decision' })
  await expect(dialog.getByRole('radio', { name: 'Approved' })).toBeDisabled()
  await page.keyboard.press('Escape')

  await first.getByRole('link', { name: 'Replace proposal' }).click()
  await expect(page.getByLabel('Reason')).toHaveValue(proposal.reason)
  await page.getByRole('button', { name: 'Propose change' }).click()

  await expect(first.getByText('Superseded')).toBeVisible()
  const replacement = page.getByRole('article', { name: 'Scope Change 3' })
  await expect(replacement.getByText('Pending approval')).toBeVisible()
  await expect(replacement.getByText('Send invoices')).toBeVisible()
})

test('a viewer reads Scope Changes but cannot propose or decide', async ({ adminApi, signIn }) => {
  const { project, id, requirementId, review } = await createConfirmedReview(adminApi)
  await adminApi.post(`${review}/scope-changes`, {
    data: { ...proposal, removals: [requirementId] },
  })

  const path = `/projects/${project.id}/user-acceptance/reviews/${id}`
  const page = await signIn('viewer', `${path}?tab=changes`)
  await expect(page.getByRole('article', { name: 'Scope Change 1' })).toBeVisible()
  for (const name of ['Propose change', 'Record decision', 'Replace proposal']) {
    await expect(page.getByText(name, { exact: true })).toHaveCount(0)
  }
  await page.goto(`${path}/changes/new`)
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})
