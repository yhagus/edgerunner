import type { APIRequestContext, Page } from '@playwright/test'
import { roleAccounts } from './support/accounts'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

async function postJson(api: APIRequestContext, url: string, data: unknown) {
  const response = await api.post(url, { data })
  expect(response.ok(), await response.text()).toBe(true)
  return response.json()
}

/** Records and confirms one check of the only criterion of a review. */
async function recordResult(
  api: APIRequestContext,
  review: string,
  result: 'met' | 'failed',
  observation: string,
) {
  await postJson(api, `${review}/delivery-updates`, {
    requirementId: (await (await api.get(`${review}/verification`)).json()).requirements[0]
      .requirementId,
    status: 'delivered',
    representative: 'Dana Ruiz',
    reportedOn: '2026-01-05',
  })
  const { requirements } = await (await api.get(`${review}/verification`)).json()
  const attempt = await postJson(api, `${review}/verification-attempts`, {
    agreementRevision: 1,
    requirementId: requirements[0].requirementId,
    criterionId: requirements[0].criteria[0].criterionId,
    result,
    observer: 'Sam Lee',
    observedOn: '2026-01-06',
    observation,
  })
  await postJson(api, `${review}/verification-attempts/confirm`, {
    agreementRevision: 1,
    attemptIds: [attempt.id],
  })
}

/** A confirmed and verified review with one Decision Maker for all of it. */
async function createVerifiedReview(api: APIRequestContext) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const area = await postJson(api, `${base}/business-areas`, { name: 'Finance' })
  const requirement = await postJson(api, `${base}/business-requirements`, {
    businessAreaId: area.id,
    reference: 'FIN-1',
    title: 'Issue invoices',
    priority: 'essential',
    criteria: [{ text: 'The customer receives the invoice', mandatory: true }],
  })
  const { id, draftVersion } = await postJson(api, `${base}/acceptance-reviews`, {
    name: 'Spring release',
    deliveryOrder: 1,
    requirementIds: [requirement.id],
  })
  const review = `${base}/acceptance-reviews/${id}`
  await postJson(api, `${review}/confirm`, { draftVersion })
  await recordResult(api, review, 'met', 'The invoice arrived')
  const assignment = await postJson(api, `${review}/responsibilities`, {
    participant: 'Fiona Ledger',
    responsibility: 'decision_maker',
  })
  const section = `/projects/${project.id}/user-acceptance`
  return { base, review, section, path: `${section}/reviews/${id}`, assignmentId: assignment.id }
}

async function openDecision(page: Page) {
  await page.getByRole('button', { name: 'Record decision of Fiona Ledger, Whole review' }).click()
  return page.getByRole('dialog', { name: 'Record decision of Fiona Ledger' })
}

test('completes a conditional acceptance and follows up on a later failure', async ({
  adminApi,
  apiAs,
  signIn,
}) => {
  // A journey across two reviews.
  test.slow()
  const spring = await createVerifiedReview(adminApi)
  const page = await signIn('admin', `${spring.path}?tab=decisions`)

  const decision = await openDecision(page)
  await decision.getByRole('radio', { name: 'Accepted with conditions' }).click()
  await decision.getByLabel('Evidence').fill('Email of the finance lead')
  await decision.getByLabel('Commitment').fill('Fix the rounding')
  await decision.getByLabel('Owner').fill('Dana Ruiz')
  await decision.getByLabel('Due date').fill('2099-01-15')
  await decision.getByRole('button', { name: 'Save decision' }).click()
  await expect(decision).toBeHidden()

  await page.getByRole('button', { name: 'Complete review' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Complete review' }).click()

  await expect(page).toHaveURL(`${spring.path}/summary`)
  await expect(page.getByText('Frozen at completion')).toBeVisible()
  const commitments = page.getByRole('region', { name: 'Outstanding commitments' })
  await expect(commitments).toContainText('Fix the rounding')
  await expect(page.getByText('The invoice arrived')).toBeVisible()
  await expect(page.getByText('Email of the finance lead')).toBeVisible()
  const frozen = await (await adminApi.get(`${spring.review}/summary`)).json()

  // Reopened, the completed review offers no changes.
  await page.goto(`${spring.path}?tab=decisions`)
  await expect(page.getByText('Fix the rounding')).toBeVisible()
  await expect(page.getByRole('button', { name: /Assign|Record decision|Revoke/ })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Propose change' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: 'Propose change' })).toHaveCount(0)
  await page.getByRole('tab', { name: 'Verification' }).click()
  await expect(page.getByText('The invoice arrived')).toBeVisible()
  await expect(
    page.getByRole('button', { name: /Record|Correct|Reverification|Confirm|Reject/ }),
  ).toHaveCount(0)
  await page.getByRole('tab', { name: 'Progress' }).click()
  await expect(page.getByText('QA has not recorded a recommendation.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Record recommendation' })).toHaveCount(0)

  await page.goto(`${spring.section}/commitments`)
  await expect(page.getByRole('list', { name: 'Commitments' })).toContainText('Fix the rounding')

  await page.goto(spring.path)
  await page.getByRole('link', { name: 'Start Follow-up Review' }).click()
  await page.getByLabel('Name').fill('Spring follow-up')
  await page.getByRole('button', { name: 'Create Follow-up Review' }).click()
  const earlier = page.getByRole('region', { name: 'Earlier acceptance' })
  await expect(earlier).toContainText('Spring release')
  await expect(earlier.getByText('Accepted with conditions').first()).toBeVisible()

  await page.getByRole('button', { name: 'Confirm scope' }).click()
  await page.getByRole('dialog').getByRole('button', { name: 'Confirm scope' }).click()
  await expect(page.getByText('Scope confirmed')).toBeVisible()
  const followUpId = new URL(page.url()).pathname.split('/').at(-1)
  const followUp = `${spring.base}/acceptance-reviews/${followUpId}`
  await recordResult(adminApi, followUp, 'failed', 'The invoice total is wrong')
  await postJson(adminApi, `${followUp}/responsibilities`, {
    participant: 'Fiona Ledger',
    responsibility: 'decision_maker',
  })

  await page.goto(`${spring.section}/reviews/${followUpId}?tab=decisions`)
  const superseding = await openDecision(page)
  await superseding.getByRole('radio', { name: 'Changes required' }).click()
  await superseding.getByLabel('Evidence').fill('Minutes of the incident meeting')
  await superseding.getByRole('combobox', { name: 'Supersedes' }).click()
  await page.getByRole('option', { name: /Spring release/ }).click()
  await superseding.getByRole('button', { name: 'Save decision' }).click()
  await expect(superseding.getByText('Say why it is superseded')).toBeVisible()
  await superseding.getByLabel('Reason').fill('Invoices are wrong since the release')
  await superseding.getByRole('button', { name: 'Save decision' }).click()
  await expect(superseding).toBeHidden()
  await expect(page.getByRole('list', { name: 'Documented responses' })).toContainText(
    'Invoices are wrong since the release',
  )

  // The completed record is as it was, and nobody can withdraw its acceptance.
  expect(await (await adminApi.get(`${spring.review}/summary`)).json()).toEqual(frozen)
  const engineerApi = await apiAs(roleAccounts.qa_engineer)
  const withdrawal = await engineerApi.post(`${spring.review}/decisions`, {
    data: {
      assignmentId: spring.assignmentId,
      agreementRevision: 1,
      outcome: 'changes_required',
      decidedOn: '2026-01-07',
      evidence: 'QA says so',
    },
  })
  expect(withdrawal.status()).toBe(409)
  expect(await withdrawal.text()).toContain('ACCEPTANCE_REVIEW_COMPLETED')
})
