import type { APIRequestContext, APIResponse, Locator } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

interface Measure {
  count: number
  percent: number | null
}

interface Measures {
  total: number
  delivered: Measure
  verified: Measure
  met: Measure
}

const measureKeys = ['delivered', 'verified', 'met'] as const
const chartNames = {
  delivered: 'Delivery Progress',
  verified: 'Verification Progress',
  met: 'Requirements Met',
} as const

async function bodyOf(response: APIResponse) {
  expect(response.ok(), await response.text()).toBe(true)
  return response.json()
}

function shown({ count, percent }: Measure, total: number): string {
  return percent === null ? 'None agreed' : `${count} of ${total} (${percent}%)`
}

/** The dated figures and the chart marks of the page are those of the API. */
async function expectFiguresOf(panel: Locator, points: { measures: Measures }[]) {
  const rows = panel.getByRole('table', { name: 'Dated figures' }).locator('tbody tr')
  await expect(rows).toHaveCount(points.length)
  for (const [index, { measures }] of points.entries()) {
    await expect(rows.nth(index).getByRole('cell')).toHaveText([
      String(measures.total),
      ...measureKeys.map((key) => shown(measures[key], measures.total)),
    ])
  }
  for (const key of measureKeys) {
    const marks = panel
      .getByRole('figure', { name: chartNames[key] })
      .locator('title')
      .filter({ hasNotText: 'Planned for' })
    const measured = points.filter(({ measures }) => measures[key].percent !== null)
    await expect(marks).toHaveCount(measured.length)
    for (const [index, { measures }] of measured.entries()) {
      await expect(marks.nth(index)).toContainText(shown(measures[key], measures.total))
    }
  }
}

/**
 * PAY-003 loses a function and gets another back twice, while an approved Scope
 * Change adds PAY-004, whose evidence QA then withdraws.
 */
async function createEventfulDelivery(api: APIRequestContext) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const { id: businessAreaId } = await bodyOf(
    await api.post(`${base}/business-areas`, { data: { name: 'Payments' } }),
  )
  const createRequirement = async (reference: string, title: string, criteria: string[]) =>
    bodyOf(
      await api.post(`${base}/business-requirements`, {
        data: {
          businessAreaId,
          reference,
          title,
          priority: 'essential',
          criteria: criteria.map((text) => ({ text, mandatory: true })),
        },
      }),
    )
  const { id: retry } = await createRequirement('PAY-003', 'Retry a payment', [
    'A retried payment charges once',
    'A failed payment can be retried',
  ])
  const { id: refund } = await createRequirement('PAY-004', 'Refund a payment', [
    'A refund reaches the customer',
  ])

  const created = await bodyOf(
    await api.post(`${base}/acceptance-reviews`, {
      data: { name: 'Version 1.0', deliveryOrder: 1, requirementIds: [retry] },
    }),
  )
  const review = `${base}/acceptance-reviews/${created.id}`
  await bodyOf(
    await api.post(`${review}/confirm`, { data: { draftVersion: created.draftVersion } }),
  )

  async function criterionIds(requirementId: string): Promise<string[]> {
    const { requirements } = await bodyOf(await api.get(`${review}/verification`))
    const requirement = requirements.find(
      (one: { requirementId: string }) => one.requirementId === requirementId,
    )
    return requirement.criteria.map((criterion: { criterionId: string }) => criterion.criterionId)
  }

  async function check(
    agreementRevision: number,
    requirementId: string,
    criterionId: string | undefined,
    result: 'met' | 'failed',
    businessImpact?: string,
  ) {
    const { id } = await bodyOf(
      await api.post(`${review}/verification-attempts`, {
        data: {
          agreementRevision,
          requirementId,
          criterionId,
          result,
          observer: 'Dana Ruiz',
          observedOn: '2026-01-05',
          observation: `It was ${result}`,
          businessImpact,
        },
      }),
    )
    await bodyOf(
      await api.post(`${review}/verification-attempts/confirm`, {
        data: { agreementRevision, attemptIds: [id] },
      }),
    )
  }

  async function makeEventful() {
    await bodyOf(
      await api.post(`${review}/delivery-updates`, {
        data: {
          requirementId: retry,
          status: 'delivered',
          representative: 'Dana Ruiz',
          reportedOn: '2026-01-05',
          note: '',
        },
      }),
    )
    const [once, again] = await criterionIds(retry)
    for (const result of ['met', 'failed', 'met', 'failed', 'met'] as const) {
      await check(1, retry, once, result)
    }
    await check(1, retry, again, 'met')
    await check(1, retry, again, 'failed', 'Customers cannot pay')

    const change = await bodyOf(
      await api.post(`${review}/scope-changes`, {
        data: {
          agreementRevision: 1,
          reason: 'Refunds are needed at launch',
          representative: 'Dana Ruiz',
          responsiblePeople: ['Sam Lee'],
          raisedOn: '2026-01-05',
          additions: [refund],
        },
      }),
    )
    await bodyOf(
      await api.post(`${review}/scope-changes/${change.id}/decision`, {
        data: { outcome: 'approved', evidence: 'Minutes', decidedOn: '2026-01-06' },
      }),
    )
    const [reaches] = await criterionIds(refund)
    await check(2, refund, reaches, 'met')
    await bodyOf(
      await api.post(`${review}/reverifications`, {
        data: {
          agreementRevision: 2,
          requirementId: refund,
          criterionId: reaches,
          reason: 'The payment provider changed',
        },
      }),
    )
  }

  return { project, base, id: created.id as string, review, makeEventful }
}

test('explains scope growth and lost function against the plan', async ({ adminApi, signIn }) => {
  const { project, base, id, review, makeEventful } = await createEventfulDelivery(adminApi)
  const path = `/projects/${project.id}/user-acceptance/reviews/${id}?tab=trend`
  const page = await signIn('qa_engineer', path)
  const panel = page.getByRole('tabpanel', { name: 'Trend' })

  await panel.getByRole('button', { name: 'Record plan' }).click()
  const dialog = page.getByRole('dialog', { name: 'Delivery plan' })
  await dialog.getByLabel('Target date').fill('2099-12-31')
  for (const [index, date] of ['2026-01-05', '2099-01-01'].entries()) {
    await dialog.getByRole('button', { name: 'Add checkpoint' }).click()
    const checkpoint = dialog.getByRole('group', { name: `Planned Checkpoint ${index + 1}` })
    await checkpoint.getByLabel('Date').fill(date)
    await checkpoint.getByLabel('Requirements Met %').fill('80')
  }
  await dialog.getByRole('button', { name: 'Save plan' }).click()
  await expect(dialog).toBeHidden()
  await expect(panel).toContainText('Target date: 2099-12-31')

  await makeEventful()
  await page.reload()

  const moved = panel.getByRole('region', { name: 'What moved in this period' })
  await expect(moved).toContainText('The Agreed Scope grew from 0 to 2 requirements.')
  await expect(moved.getByRole('list', { name: 'Changes to the Agreed Scope' })).toContainText(
    'Revision 2 added PAY-004 Refund a payment.',
  )
  const broke = moved.getByRole('list', { name: 'What broke' })
  await expect(broke).toContainText(
    'PAY-003 Retry a payment stopped working: “A failed payment can be retried”.',
  )
  await expect(broke).toContainText('What it costs the business: Customers cannot pay')
  await expect(
    moved.getByRole('list', { name: 'What was restored' }).getByRole('listitem'),
  ).toHaveCount(2)
  await expect(moved.getByRole('list', { name: 'Evidence QA withdrew' })).toContainText(
    'Why: The payment provider changed. This is not a confirmed failure.',
  )
  await expect(
    moved.getByRole('list', { name: 'Still not working at the end of the period' }),
  ).toContainText('A failed payment can be retried')

  const trend = await bodyOf(await adminApi.get(`${review}/trend`))
  await expectFiguresOf(panel, trend.points)

  const checkpoints = panel.getByRole('table', { name: 'Planned and actual' }).locator('tbody tr')
  await expect(checkpoints.nth(0).getByRole('cell').nth(2)).toContainText('Planned 80%')
  await expect(checkpoints.nth(0).getByRole('cell').nth(2)).toContainText('Actual None agreed')
  await expect(checkpoints.nth(1).getByRole('cell').nth(2)).toContainText('Date not reached')

  // A day before anything was recorded.
  const yesterday = new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString().slice(0, 10)
  const earlier = await bodyOf(
    await adminApi.get(`${review}/trend?to=${yesterday}T23:59:59.999999Z`),
  )
  await panel.getByLabel('Until').fill(yesterday)
  await expect(panel).toContainText('No scope had been agreed in this period')
  await expect(panel).toContainText('No Planned Checkpoints had been recorded')
  expect(earlier.points.map((point: { measures: Measures }) => point.measures.total)).toEqual([0])

  // A parallel line agrees PAY-003 too, and is chosen for today.
  const { requirements } = await bodyOf(await adminApi.get(`${review}/verification`))
  const shop = await bodyOf(
    await adminApi.post(`${base}/acceptance-reviews`, {
      data: {
        name: 'Shop 1.0',
        deliverySequence: 'Shop',
        deliveryOrder: 1,
        requirementIds: [requirements[0].requirementId],
      },
    }),
  )
  await bodyOf(
    await adminApi.post(`${base}/acceptance-reviews/${shop.id}/confirm`, {
      data: { draftVersion: shop.draftVersion },
    }),
  )
  const today = new Date().toISOString().slice(0, 10)
  const { combined } = await bodyOf(
    await adminApi.get(`${base}/acceptance-overview?reviewIds=${id}`),
  )
  await page.goto(`/projects/${project.id}/user-acceptance/overview?reviewId=${id}&at=${today}`)
  const figures = page.getByRole('region', { name: 'Combined figures' })
  const payments = figures.getByRole('row', { name: /Payments/ }).getByRole('cell')
  for (const [index, key] of measureKeys.entries()) {
    await expect(payments.nth(index)).toHaveText(
      shown(combined.measures[key], combined.measures.total),
    )
  }

  await page.getByLabel('As of').fill(yesterday)
  await expect(page.getByText('No Acceptance Review existed then')).toBeVisible()
})

test('lets a viewer read the trend but not record a plan', async ({ adminApi, signIn }) => {
  const { project, id } = await createEventfulDelivery(adminApi)
  const page = await signIn(
    'viewer',
    `/projects/${project.id}/user-acceptance/reviews/${id}?tab=trend`,
  )

  await expect(page.getByRole('heading', { name: 'Delivery plan' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Record plan' })).toHaveCount(0)
})
