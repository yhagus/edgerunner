import { randomUUID } from 'node:crypto'
import type { APIRequestContext } from '@playwright/test'
import { createChatThread, createSharedAuthProfile } from './support/chats'
import { createEmptyGitRemote } from './support/git-remote'
import { createProject, createSyncedRepository, syncRepository } from './support/projects'
import { createQaAsset } from './support/qa-assets'
import { scriptRunner } from './support/runner'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

const spec = 'tests/api/payment.spec.ts'
const charge = 'A payment is charged once'
const receipt = 'A receipt is emailed'

async function createdId(api: APIRequestContext, path: string, data: Record<string, unknown>) {
  const created = await api.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
  return (await created.json()).id as string
}

test('rechecks a payment after a repository change under revocable rules', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  test.slow()
  const project = await createProject(adminApi)
  const environment = await createTargetEnvironment(adminApi, project.id, {
    name: 'dev',
    isDefault: true,
  })
  const remote = await createEmptyGitRemote(stack.storage)
  const base = await remote.commit('main', { 'app/pay.txt': 'one charge\n' })
  const repository = await createSyncedRepository(adminApi, project.id, remote.url)
  await createQaAsset(adminApi, project.id, spec, '// pays\n')

  const api = `/api/v1/projects/${project.id}`
  const businessAreaId = await createdId(adminApi, `${api}/business-areas`, { name: 'Billing' })
  const requirementId = await createdId(adminApi, `${api}/business-requirements`, {
    businessAreaId,
    reference: 'PAY-1',
    title: 'Take payments',
    priority: 'essential',
    criteria: [
      { text: charge, mandatory: true },
      { text: receipt, mandatory: true },
    ],
  })
  const reviewId = await createdId(adminApi, `${api}/acceptance-reviews`, {
    name: 'Payment release',
    deliveryOrder: 1,
    requirementIds: [requirementId],
  })
  const review = `${api}/acceptance-reviews/${reviewId}`
  const confirmed = await adminApi.post(`${review}/confirm`, { data: { draftVersion: 1 } })
  expect(confirmed.status(), await confirmed.text()).toBe(200)
  const { scope } = await confirmed.json()
  const [chargeId, receiptId] = scope.requirements[0].criteria.map(({ id }: { id: string }) => id)

  // The earlier evidence: a Test Run of the first commit.
  const launched = await engineerApi.post(`${api}/test-runs`, {
    data: { targetEnvironmentId: environment.id, mode: 'ui_headless', tags: ['@baseline'] },
  })
  expect(launched.status(), await launched.text()).toBe(201)
  const run = await launched.json()
  await expect
    .poll(async () => (await (await adminApi.get(`${api}/test-runs/${run.id}`)).json()).status)
    .not.toMatch(/queued|running/)
  const attemptId = await createdId(engineerApi, `${review}/verification-attempts`, {
    agreementRevision: 1,
    requirementId,
    criterionId: chargeId,
    result: 'met',
    observer: 'Sam Lee',
    observedOn: '2026-01-05',
    observation: 'Charged once',
    testRunIds: [run.id],
  })
  const official = await engineerApi.post(`${review}/verification-attempts/confirm`, {
    data: { agreementRevision: 1, attemptIds: [attemptId] },
  })
  expect(official.ok(), await official.text()).toBe(true)

  const head = await remote.commit('main', { 'app/pay.txt': 'two charges\n' })
  await syncRepository(adminApi, repository)

  const authProfile = await createSharedAuthProfile(adminApi)
  const thread = await createChatThread(engineerApi, environment, 'Payment rechecks')
  const threadPath = `${api}/chat-threads/${thread.id}`
  const focused = await engineerApi.put(`${threadPath}/acceptance-focus`, { data: { reviewId } })
  expect(focused.ok(), await focused.text()).toBe(true)

  const tag = randomUUID().slice(0, 8)
  const script = (match: string, name: string, input: Record<string, unknown>) =>
    scriptRunner(stack.runnerDirectory, {
      match,
      turn: [{ tool: { name, input } }, { text: `Done ${match}` }],
    })
  await script(`cover ${tag}`, 'record_coverage_assessment', {
    criteria: [{ requirementId, criterionId: chargeId, coverage: 'covered', assets: [spec] }],
  })
  const sent = await engineerApi.post(`${threadPath}/turns`, {
    data: { prompt: `cover ${tag}`, authProfileId: authProfile.id },
  })
  expect(sent.status(), await sent.text()).toBe(201)
  let proposalId = ''
  await expect(async () => {
    const coverage = await (await engineerApi.get(`${review}/coverage`)).json()
    proposalId = coverage.requirements[0].criteria[0].proposal.id
  }).toPass({ intervals: [100] })
  const covered = await engineerApi.post(`${review}/coverage/confirm`, {
    data: { entryIds: [proposalId] },
  })
  expect(covered.ok(), await covered.text()).toBe(true)

  const affected = (criterionId: string) => ({
    requirementId,
    criterionId,
    reason: 'The payment code changed',
    files: [{ repository: repository.name, path: 'app/pay.txt' }],
  })
  await script(`assess ${tag}`, 'record_change_impact', {
    comparisons: [{ repository: repository.name, base, head }],
    impacts: [affected(chargeId), affected(receiptId)],
    outOfScope: [{ description: 'Refunds may be charged twice' }],
  })

  const page = await signIn('qa_engineer', `/projects/${project.id}/chat/${thread.id}`)
  await page.getByRole('textbox', { name: 'Prompt' }).fill(`assess ${tag}`)
  const focus = page.getByRole('region', { name: 'Acceptance focus' })
  await focus.getByRole('button', { name: 'Assess recent changes' }).click()
  await page.getByRole('button', { name: 'Send' }).click()
  await expect(page.getByText(`Done assess ${tag}`)).toBeVisible()

  await page.goto(`/projects/${project.id}/user-acceptance/reviews/${reviewId}?tab=impact`)
  const impacts = page.getByRole('region', { name: 'Possibly affected' })
  const charged = impacts.getByRole('article').filter({ hasText: charge })
  await expect(charged.getByText('The payment code changed')).toBeVisible()
  await expect(charged.getByText(`${base.slice(0, 8)} to ${head.slice(0, 8)}`)).toBeVisible()
  await expect(charged.getByText('Met', { exact: true }).first()).toBeVisible()
  await expect(page.getByText('Refunds may be charged twice')).toBeVisible()

  // Excluded: no rule names them.
  const outcome = page.getByRole('region', { name: 'Automatic checks' })
  await impacts.getByRole('checkbox', { name: charge }).check()
  await impacts.getByRole('checkbox', { name: receipt }).check()
  await impacts.getByRole('button', { name: 'Run selected checks (2)' }).click()
  await expect(outcome.getByText('Test Runs started: 0')).toBeVisible()
  await expect(outcome.getByText(`${charge}: No rule of yours authorizes it`)).toBeVisible()

  async function authorize() {
    await impacts.getByRole('button', { name: 'Authorize automatic checks' }).click()
    const dialog = page.getByRole('dialog', { name: 'Authorize automatic checks' })
    await dialog.getByRole('combobox', { name: 'Target Environment' }).click()
    await page.getByRole('option', { name: 'dev' }).click()
    await dialog.getByRole('button', { name: 'Authorize', exact: true }).click()
    await expect(dialog).toBeHidden()
  }
  await authorize()

  // Allowed: the covered criterion runs, the uncovered one does not.
  const first = page.getByRole('listitem', { name: 'Rule 1' })
  await first.getByRole('button', { name: 'Run now' }).click()
  await expect(outcome.getByText('Test Runs started: 1')).toBeVisible()
  await expect(
    outcome.getByText(`${receipt}: No confirmed coverage names a Test Spec that exists`),
  ).toBeVisible()
  await expect(first.getByRole('link', { name: 'Test Run' })).toBeVisible()
  await expect(charged.getByText('Met', { exact: true }).first()).toBeVisible()

  await first.getByRole('button', { name: 'Revoke' }).click()
  const revoke = page.getByRole('dialog', { name: 'Revoke this check rule?' })
  await revoke.getByRole('button', { name: 'Revoke rule' }).click()
  await expect(first.getByText('Revoked')).toBeVisible()
  await impacts.getByRole('button', { name: 'Run selected checks (2)' }).click()
  await expect(outcome.getByText(`${charge}: Its rule was revoked`)).toBeVisible()

  // QA asks for fresh evidence, confirms the Regression and verifies the correction.
  await charged.getByRole('button', { name: 'Require Reverification' }).click()
  const reverify = page.getByRole('dialog', { name: 'Require Reverification' })
  await reverify.getByLabel('Why the evidence no longer applies').fill('Payments changed')
  await reverify.getByRole('button', { name: 'Withdraw evidence' }).click()
  await expect(reverify).toBeHidden()
  await charged.getByRole('link', { name: 'Open verification' }).click()

  const card = page.getByRole('article', { name: 'Take payments' })
  const criterion = card.getByRole('region', { name: charge })
  async function check(number: number, result: 'Met' | 'Failed', observation: string) {
    await criterion.getByRole('button', { name: 'Record check' }).click()
    const dialog = page.getByRole('dialog', { name: 'Record a check' })
    await dialog.getByRole('radio', { name: result }).click()
    await dialog.getByLabel('Observed by').fill('Sam Lee')
    await dialog.getByLabel('Observation').fill(observation)
    await dialog.getByRole('button', { name: 'Save check' }).click()
    await expect(dialog).toBeHidden()
    const recorded = criterion.getByRole('listitem', { name: `Check ${number}` })
    await recorded.getByRole('button', { name: 'Confirm result' }).click()
    await expect(recorded.getByRole('button', { name: 'Confirm result' })).toBeHidden()
  }
  await check(2, 'Failed', 'Charged twice')
  await expect(criterion.getByText('Failed', { exact: true }).first()).toBeVisible()
  await check(3, 'Met', 'Charged once again')
  await expect(criterion.getByText('Restored').first()).toBeVisible()
  await expect(criterion.getByRole('listitem', { name: 'Check 1' })).toContainText('Charged once')
  await expect(criterion.getByRole('listitem', { name: 'Check 2' })).toContainText('Charged twice')

  // A completed review only lets a rule be revoked.
  await page.getByRole('tab', { name: 'Change impact' }).click()
  await impacts.getByRole('checkbox', { name: charge }).check()
  await authorize()
  await expect(page.getByRole('listitem', { name: 'Rule 2' })).toBeVisible()
  const completed = await adminApi.post(`${review}/complete`, { data: { agreementRevision: 1 } })
  expect(completed.ok(), await completed.text()).toBe(true)
  await page.reload()
  const second = page.getByRole('listitem', { name: 'Rule 2' })
  await expect(second.getByRole('button', { name: 'Revoke' })).toBeVisible()
  for (const name of ['Run now', 'New check rule', 'Require Reverification', 'Dismiss']) {
    await expect(page.getByRole('button', { name })).toHaveCount(0)
  }
})
