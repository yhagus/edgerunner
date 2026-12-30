import type { APIRequestContext } from '@playwright/test'
import { createChatThread, createSharedAuthProfile } from './support/chats'
import { createProject } from './support/projects'
import { createQaAsset } from './support/qa-assets'
import { scriptRunner } from './support/runner'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

async function createdId(api: APIRequestContext, path: string, data: Record<string, unknown>) {
  const created = await api.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
  return (await created.json()).id as string
}

async function createStage(adminApi: APIRequestContext) {
  const project = await createProject(adminApi)
  const environment = await createTargetEnvironment(adminApi, project.id, { name: 'dev' })
  const authProfile = await createSharedAuthProfile(adminApi)
  await createQaAsset(adminApi, project.id, 'scenarios/invoice.md', '# Invoices\n')
  const base = `/api/v1/projects/${project.id}`
  const businessAreaId = await createdId(adminApi, `${base}/business-areas`, { name: 'Billing' })
  const requirement = (reference: string, title: string, text: string) =>
    createdId(adminApi, `${base}/business-requirements`, {
      businessAreaId,
      reference,
      title,
      priority: 'essential',
      criteria: [{ text, mandatory: true }],
    })
  const invoices = await requirement('FIN-7', 'Issue invoices', 'An invoice is emailed')
  const refunds = await requirement('FIN-8', 'Pay refunds', 'A refund arrives within a week')
  const reviewId = await createdId(adminApi, `${base}/acceptance-reviews`, {
    name: 'Spring release',
    deliveryOrder: 1,
    requirementIds: [invoices],
  })
  const review = `${base}/acceptance-reviews/${reviewId}`
  const confirmed = await adminApi.post(`${review}/confirm`, { data: { draftVersion: 1 } })
  expect(confirmed.status(), await confirmed.text()).toBe(200)

  /** The IDs under which the agent names the first criterion of a requirement. */
  async function criterionOf(reference: string) {
    const { scope } = await (await adminApi.get(review)).json()
    const found = scope.requirements.find(
      (one: { reference: string }) => one.reference === reference,
    )
    return { requirementId: found.requirementId, criterionId: found.criteria[0].id }
  }

  return { project, environment, authProfile, review, refunds, criterionOf }
}

test('assesses coverage again after the approved scope changed', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  const { project, environment, authProfile, review, refunds, criterionOf } =
    await createStage(adminApi)
  const thread = await createChatThread(engineerApi, environment, 'Release testing')
  const threadPath = `/api/v1/projects/${project.id}/chat-threads/${thread.id}`
  // The composer offers the Auth Profile of the thread's last turn again.
  const sent = await engineerApi.post(`${threadPath}/turns`, {
    data: { prompt: 'Hello', authProfileId: authProfile.id },
  })
  expect(sent.status(), await sent.text()).toBe(201)
  const tag = project.id.slice(0, 8)
  const script = (match: string, input: Record<string, unknown>) =>
    scriptRunner(stack.runnerDirectory, {
      match,
      turn: [{ tool: { name: 'record_coverage_assessment', input } }, { text: `Done ${match}` }],
    })
  await script(`first ${tag}`, {
    criteria: [
      {
        ...(await criterionOf('FIN-7')),
        coverage: 'covered',
        assets: ['scenarios/invoice.md'],
        note: 'The email is checked',
      },
    ],
    outOfScope: [{ description: 'Invoices in other currencies', reason: 'Rounding' }],
  })

  const page = await signIn('qa_engineer', `/projects/${project.id}/chat/${thread.id}`)

  await page.getByRole('button', { name: 'Select Acceptance Review' }).click()
  const dialog = page.getByRole('dialog', { name: 'Acceptance focus' })
  await dialog.getByRole('combobox', { name: 'Acceptance Review' }).click()
  await page.getByRole('option', { name: 'Spring release' }).click()
  await dialog.getByRole('combobox', { name: 'Business Area' }).click()
  await page.getByRole('option', { name: 'Billing' }).click()
  await dialog.getByLabel('Testing focus').fill('Emails')
  await dialog.getByRole('button', { name: 'Save focus' }).click()
  const focus = page.getByRole('region', { name: 'Acceptance focus' })
  await expect(focus.getByText('Revision 1 · Billing · Emails')).toBeVisible()

  async function assess(match: string) {
    await page.getByRole('textbox', { name: 'Prompt' }).fill(match)
    await focus.getByRole('button', { name: 'Assess coverage' }).click()
    await page.getByRole('button', { name: 'Send' }).click()
    await expect(page.getByText(`Done ${match}`)).toBeVisible()
  }
  await assess(`first ${tag}`)

  await focus.getByRole('link', { name: 'Coverage' }).click()
  const invoices = page.getByRole('article', { name: 'FIN-7' })
  const proposal = invoices.getByRole('region', { name: 'Proposal' })
  await expect(proposal.getByRole('link', { name: 'scenarios/invoice.md' })).toBeVisible()
  await expect(invoices.getByText('Not assessed')).toBeVisible()
  await expect(page.getByText('Invoices in other currencies')).toBeVisible()
  await proposal.getByRole('button', { name: 'Confirm' }).click()
  await expect(proposal).toBeHidden()
  await expect(invoices.getByText('Covered', { exact: true })).toBeVisible()

  const change = await adminApi.post(`${review}/scope-changes`, {
    data: {
      agreementRevision: 1,
      reason: 'Refunds are part of this release',
      representative: 'Dana Ruiz',
      responsiblePeople: ['Sam Lee'],
      raisedOn: '2026-01-05',
      additions: [refunds],
    },
  })
  expect(change.status(), await change.text()).toBe(201)
  // A pending proposal is not part of what gets assessed.
  await page.reload()
  await expect(invoices).toBeVisible()
  await expect(page.getByRole('article', { name: 'FIN-8' })).toBeHidden()
  const { id } = await change.json()
  const approved = await adminApi.post(`${review}/scope-changes/${id}/decision`, {
    data: { outcome: 'approved', evidence: 'Minutes', decidedOn: '2026-01-06' },
  })
  expect(approved.status(), await approved.text()).toBe(200)
  await script(`second ${tag}`, {
    criteria: [{ ...(await criterionOf('FIN-8')), coverage: 'manual' }],
  })

  await page.goBack()
  await expect(focus.getByText('Revision 2 · Billing · Emails')).toBeVisible()
  await assess(`second ${tag}`)

  await focus.getByRole('link', { name: 'Coverage' }).click()
  const added = page.getByRole('article', { name: 'FIN-8' })
  await added.getByRole('button', { name: 'Confirm' }).click()
  await expect(added.getByText('Needs manual work', { exact: true })).toBeVisible()
  await expect(invoices.getByText('Covered', { exact: true })).toBeVisible()
})
