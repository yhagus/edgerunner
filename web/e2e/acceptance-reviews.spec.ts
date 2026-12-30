import type { APIRequestContext, Page } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

/** A requirement in the library of a new Project. */
async function createLibrary(api: APIRequestContext) {
  const project = await createProject(api)
  const base = `/api/v1/projects/${project.id}`
  const area = await api.post(`${base}/business-areas`, { data: { name: 'Billing' } })
  const { id: businessAreaId } = await area.json()
  const created = await api.post(`${base}/business-requirements`, {
    data: {
      businessAreaId,
      reference: 'FIN-7',
      title: 'Issue invoices',
      priority: 'essential',
      criteria: [{ text: 'An invoice is emailed', mandatory: true }],
    },
  })
  expect(created.status(), await created.text()).toBe(201)
  const { id: requirementId } = await created.json()
  return { project, base, requirementId }
}

async function choose(page: Page, field: string, option: string | RegExp) {
  await page.getByRole('combobox', { name: field }).click()
  await page.getByRole('option', { name: option }).click()
}

async function confirmScope(page: Page) {
  await page.getByRole('button', { name: 'Confirm scope' }).click()
  const dialog = page.getByRole('dialog', { name: 'Confirm the Agreed Scope?' })
  await dialog.getByRole('button', { name: 'Confirm scope' }).click()
  await expect(dialog).toBeHidden()
  await expect(page.getByText('Scope confirmed')).toBeVisible()
}

test('prepares a second review from the first, leaving the first agreement unchanged', async ({
  adminApi,
  signIn,
}) => {
  const { project, base, requirementId } = await createLibrary(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}`)
  await page
    .getByRole('navigation', { name: 'Project' })
    .getByRole('link', { name: 'User Acceptance' })
    .click()

  await page.getByRole('link', { name: 'New review' }).click()
  await page.getByLabel('Name').fill('Spring release')
  await page.getByLabel('Version').fill('2.0')
  await page.getByRole('button', { name: 'Create review' }).click()
  await expect(page.getByRole('heading', { name: 'Spring release' })).toBeVisible()

  await page.getByRole('button', { name: 'Add requirements' }).click()
  const adding = page.getByRole('dialog', { name: 'Add requirements' })
  await adding.getByRole('checkbox', { name: 'FIN-7 Issue invoices' }).check()
  await adding.getByRole('button', { name: 'Add to draft' }).click()
  await expect(adding).toBeHidden()

  await page.getByRole('link', { name: 'Edit draft' }).click()
  await page.getByRole('button', { name: 'Add exclusion' }).click()
  await page.getByRole('textbox', { name: 'Exclusion 1' }).fill('Credit notes come later')
  await page.getByRole('button', { name: 'Save draft' }).click()
  await confirmScope(page)
  const firstId = page.url().split('/').pop()
  const first = await (await adminApi.get(`${base}/acceptance-reviews/${firstId}`)).json()

  await page.getByRole('link', { name: 'All reviews' }).click()
  await page.getByRole('link', { name: 'New review' }).click()
  await page.getByLabel('Name').fill('Summer release')
  await page.getByLabel('Delivery Order').fill('2')
  await choose(page, 'Start from', 'Spring release')
  await page.getByRole('button', { name: 'Create review' }).click()
  await expect(page.getByRole('heading', { name: 'Summer release' })).toBeVisible()

  await page.getByRole('link', { name: 'Edit draft' }).click()
  await page.getByRole('textbox', { name: 'Criterion 1' }).fill('An invoice is emailed in a day')
  await page.getByRole('button', { name: 'Save draft' }).click()
  await expect(page.getByText('An invoice is emailed in a day')).toBeVisible()
  await expect(page.getByText('Credit notes come later')).toBeVisible()
  await confirmScope(page)
  await expect(page.getByRole('link', { name: 'Edit draft' })).toHaveCount(0)

  await page.getByRole('link', { name: 'All reviews' }).click()
  await page.getByRole('link', { name: 'Spring release' }).click()
  await page.getByRole('tab', { name: 'Original agreement' }).click()
  await expect(page.getByText('An invoice is emailed', { exact: true })).toBeVisible()
  await expect(page.getByText('Confirmed by')).toBeVisible()

  const unchanged = await (await adminApi.get(`${base}/acceptance-reviews/${firstId}`)).json()
  expect(unchanged.originalAgreement).toEqual(first.originalAgreement)

  const edit = await adminApi.patch(`${base}/acceptance-reviews/${firstId}`, {
    data: { draftVersion: unchanged.draftVersion, name: 'Changed' },
  })
  expect(edit.status()).toBe(409)
  expect((await edit.json()).errorCode).toBe('ACCEPTANCE_REVIEW_CONFIRMED')

  const elsewhere = await createLibrary(adminApi)
  for (const data of [{ requirementIds: [requirementId] }, { sourceReviewId: firstId }]) {
    const foreign = await adminApi.post(`${elsewhere.base}/acceptance-reviews`, {
      data: { name: 'Borrowed', deliveryOrder: 1, ...data },
    })
    expect(foreign.status()).toBe(400)
  }
})

test('a viewer reads reviews but changes nothing', async ({ adminApi, signIn }) => {
  const { project, base, requirementId } = await createLibrary(adminApi)
  const created = await adminApi.post(`${base}/acceptance-reviews`, {
    data: { name: 'Spring release', deliveryOrder: 1, requirementIds: [requirementId] },
  })
  expect(created.status(), await created.text()).toBe(201)
  const { id } = await created.json()

  const reviews = `/projects/${project.id}/user-acceptance/reviews`
  const page = await signIn('viewer', `/projects/${project.id}/user-acceptance`)
  await expect(page).toHaveURL(new RegExp(`${reviews}$`))
  await expect(page.getByRole('link', { name: 'New review' })).toHaveCount(0)

  await page.getByRole('link', { name: 'Spring release' }).click()
  await expect(page.getByRole('heading', { name: 'Issue invoices' })).toBeVisible()
  for (const name of ['Add requirements', 'Edit draft', 'Confirm scope']) {
    await expect(page.getByText(name, { exact: true })).toHaveCount(0)
  }
  for (const path of [`${reviews}/new`, `${reviews}/${id}/edit`]) {
    await page.goto(path)
    await expect(page.getByText('You do not have access to this page')).toBeVisible()
  }

  await page.goto(reviews)
  await page.getByRole('link', { name: 'Requirement library' }).click()
  await expect(page.getByRole('link', { name: 'Issue invoices' })).toBeVisible()
})

test('adds the scope of a previous review to a draft, exclusions included', async ({
  adminApi,
  signIn,
}) => {
  const { project, base, requirementId } = await createLibrary(adminApi)
  const created = await adminApi.post(`${base}/acceptance-reviews`, {
    data: { name: 'Spring release', deliveryOrder: 1, requirementIds: [requirementId] },
  })
  const source = await created.json()
  await adminApi.patch(`${base}/acceptance-reviews/${source.id}`, {
    data: {
      draftVersion: source.draftVersion,
      exclusions: [{ description: 'Credit notes come later' }],
    },
  })
  const draft = await adminApi.post(`${base}/acceptance-reviews`, {
    data: { name: 'Summer release', deliveryOrder: 2 },
  })
  const { id } = await draft.json()

  const page = await signIn('qa_engineer', `/projects/${project.id}/user-acceptance/reviews/${id}`)
  await page.getByRole('button', { name: 'Add requirements' }).click()
  const adding = page.getByRole('dialog', { name: 'Add requirements' })
  await adding.getByRole('combobox', { name: 'Choose from' }).click()
  await page.getByRole('option', { name: 'Spring release' }).click()
  await expect(adding.getByRole('checkbox', { name: 'FIN-7 Issue invoices' })).toBeChecked()
  await adding.getByRole('button', { name: 'Add to draft' }).click()

  await expect(page.getByRole('heading', { name: 'Issue invoices' })).toBeVisible()
  await expect(page.getByText('Credit notes come later')).toBeVisible()
})
