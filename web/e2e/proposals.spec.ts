import type { APIRequestContext } from '@playwright/test'
import { createChatThread, createSharedAuthProfile } from './support/chats'
import { createQaFinding } from './support/qa-findings'
import { scriptRunner } from './support/runner'
import { expect, test } from './support/test'
import { createTestRunStage } from './support/test-runs'

async function createdId(api: APIRequestContext, path: string, data: Record<string, unknown>) {
  const created = await api.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
  return (await created.json()).id as string
}

/** A confirmed review with one criterion, two ended Test Runs and a QA Finding. */
async function createStage(adminApi: APIRequestContext, runnerDirectory: string) {
  const runs = await createTestRunStage(adminApi, runnerDirectory)
  const base = `/api/v1/projects/${runs.project.id}`
  const businessAreaId = await createdId(adminApi, `${base}/business-areas`, { name: 'Billing' })
  const requirementId = await createdId(adminApi, `${base}/business-requirements`, {
    businessAreaId,
    reference: 'FIN-7',
    title: 'Issue invoices',
    priority: 'essential',
    criteria: [{ text: 'An invoice is emailed', mandatory: true }],
  })
  const reviewId = await createdId(adminApi, `${base}/acceptance-reviews`, {
    name: 'Spring release',
    releaseVersion: '2.4',
    deliveryOrder: 1,
    requirementIds: [requirementId],
  })
  const review = `${base}/acceptance-reviews/${reviewId}`
  const confirmed = await adminApi.post(`${review}/confirm`, { data: { draftVersion: 1 } })
  expect(confirmed.status(), await confirmed.text()).toBe(200)
  const { scope } = await (await adminApi.get(review)).json()
  const criterion = { requirementId, criterionId: scope.requirements[0].criteria[0].id as string }

  const first = await runs.launch()
  await runs.waitUntilOver(first.id)
  const second = await runs.launch()
  await runs.waitUntilOver(second.id)
  await createQaFinding(adminApi, runs.project.id, { title: 'Invoice email is late' })

  return {
    project: runs.project,
    environment: runs.environment,
    reviewId,
    criterion,
    first,
    second,
  }
}

test('combines two runs, a QA Finding and a manual check into a confirmed result', async ({
  adminApi,
  engineerApi,
  signIn,
  stack,
}) => {
  test.slow()
  const stage = await createStage(adminApi, stack.runnerDirectory)
  const { project, environment, reviewId, criterion, first, second } = stage
  const authProfile = await createSharedAuthProfile(adminApi)
  const thread = await createChatThread(engineerApi, environment, 'Release testing')
  const threadPath = `/api/v1/projects/${project.id}/chat-threads/${thread.id}`
  // The composer offers the Auth Profile of the thread's last turn again.
  const sent = await engineerApi.post(`${threadPath}/turns`, {
    data: { prompt: 'Hello', authProfileId: authProfile.id },
  })
  expect(sent.status(), await sent.text()).toBe(201)
  const match = `verify ${project.id.slice(0, 8)}`
  const proposal = (result: string, observation: string, runId: string) => ({
    ...criterion,
    result,
    observation,
    testRunIds: [runId],
  })
  await scriptRunner(stack.runnerDirectory, {
    match,
    turn: [
      {
        tool: {
          name: 'record_verification_results',
          input: {
            results: [
              proposal('met', 'The first run sent the invoice', first.id),
              proposal('failed', 'The second run timed out', second.id),
            ],
          },
        },
      },
      { text: `Done ${match}` },
    ],
  })

  const page = await signIn('qa_engineer', `/projects/${project.id}/chat/${thread.id}`)

  await page.getByRole('button', { name: 'Select Acceptance Review' }).click()
  const focusDialog = page.getByRole('dialog', { name: 'Acceptance focus' })
  await focusDialog.getByRole('combobox', { name: 'Acceptance Review' }).click()
  await page.getByRole('option', { name: 'Spring release' }).click()
  await focusDialog.getByRole('button', { name: 'Save focus' }).click()
  const focus = page.getByRole('region', { name: 'Acceptance focus' })

  await page.getByRole('textbox', { name: 'Prompt' }).fill(match)
  await focus.getByRole('button', { name: 'Verify outstanding requirements' }).click()
  const plan = page.getByRole('dialog', { name: 'Verify outstanding requirements' })
  await expect(plan.getByText('Delivery under evaluation: Spring release')).toBeVisible()
  await expect(plan.getByRole('checkbox', { name: 'An invoice is emailed' })).toBeChecked()
  await plan.getByRole('button', { name: 'Authorize these checks' }).click()
  await expect(focus.getByText('Criteria the agent may check: 1')).toBeVisible()

  // Saving the focus again must not take the authorization away.
  await focus.getByRole('button', { name: 'Change acceptance focus' }).click()
  await focusDialog.getByLabel('Testing focus').fill('Emails')
  await focusDialog.getByRole('button', { name: 'Save focus' }).click()
  await expect(focusDialog).toBeHidden()
  await expect(focus.getByText('Revision 1 · All Business Areas · Emails')).toBeVisible()
  await expect(focus.getByText('Criteria the agent may check: 1')).toBeVisible()

  await page.getByRole('button', { name: 'Send' }).click()
  await expect(page.getByText(`Done ${match}`)).toBeVisible()

  await page.goto(`/projects/${project.id}/user-acceptance/reviews/${reviewId}?tab=verification`)
  const card = page.getByRole('article', { name: 'Issue invoices' })
  const passed = card.getByRole('listitem', { name: 'Check 1' })
  const timedOut = card.getByRole('listitem', { name: 'Check 2' })
  await expect(passed.getByText('Proposed by the agent')).toBeVisible()
  await expect(passed.getByText('Not confirmed')).toBeVisible()
  await expect(passed.getByRole('link', { name: /passed/ })).toBeVisible()
  // A proposal of the agent changes nothing before QA acts.
  await expect(card.getByText('Awaiting verification').first()).toBeVisible()

  await card.getByRole('button', { name: 'Record check' }).click()
  const record = page.getByRole('dialog', { name: 'Record a check' })
  await record.getByRole('radio', { name: 'Met' }).click()
  await record.getByLabel('Observed by').fill('Sam Lee')
  await record.getByLabel('Observation').fill('Both runs and my inbox agree')
  await record.getByRole('button', { name: 'Test Runs' }).click()
  const runOptions = page.getByRole('option')
  await expect(runOptions).toHaveCount(2)
  await runOptions.nth(0).click()
  await runOptions.nth(1).click()
  await page.keyboard.press('Escape')
  await record.getByRole('button', { name: 'QA Findings' }).click()
  await page.getByRole('option', { name: 'Invoice email is late' }).click()
  await page.keyboard.press('Escape')
  await record.getByRole('button', { name: 'Save check' }).click()
  await expect(record).toBeHidden()

  const manual = card.getByRole('listitem', { name: 'Check 3' })
  const cited = manual.getByRole('list', { name: 'Cited evidence' })
  await expect(cited.getByRole('listitem')).toHaveCount(3)
  await expect(cited.getByRole('link', { name: 'Invoice email is late' })).toBeVisible()

  await timedOut.getByRole('button', { name: 'Reject' }).click()
  const rejection = page.getByRole('dialog', { name: 'Reject this result?' })
  await rejection.getByLabel('Reason').fill('The runner was overloaded')
  await rejection.getByRole('button', { name: 'Reject' }).click()
  await expect(rejection).toBeHidden()
  await expect(timedOut.getByText('Rejected', { exact: true })).toBeVisible()
  await expect(timedOut.getByText('The runner was overloaded')).toBeVisible()
  await expect(timedOut.getByRole('button', { name: 'Confirm result' })).toBeHidden()

  await passed.getByRole('checkbox').click()
  await manual.getByRole('checkbox').click()
  await page.getByRole('button', { name: 'Confirm selected (2)' }).click()
  await page.getByRole('button', { name: 'Confirm results' }).click()
  await expect(card.getByText('Meets expectations').first()).toBeVisible()

  await page.goto(`/projects/${project.id}/chat/${thread.id}`)
  await focus.getByRole('button', { name: 'Recheck outstanding issues' }).click()
  const recheck = page.getByRole('dialog', { name: 'Recheck outstanding issues' })
  await expect(recheck.getByText('No failure here is waiting for a recheck.')).toBeVisible()
})
