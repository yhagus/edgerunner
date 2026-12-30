import type { Page } from '@playwright/test'
import { createProject } from './support/projects'
import { expect, test } from './support/test'

function row(page: Page, text: string) {
  return page.getByRole('row').filter({ hasText: text })
}

function criterion(page: Page, place: number) {
  return page.getByRole('group', { name: `Criterion ${place}`, exact: true })
}

async function choose(page: Page, field: string, option: string) {
  await page.getByRole('combobox', { name: field }).click()
  await page.getByRole('option', { name: option }).click()
}

test('prepares a requirement, finds it again by its reference and edits it', async ({
  adminApi,
  signIn,
}) => {
  const project = await createProject(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}`)
  await page
    .getByRole('navigation', { name: 'Project' })
    .getByRole('link', { name: 'User Acceptance' })
    .click()

  await page.getByRole('button', { name: 'New Business Area' }).click()
  const dialog = page.getByRole('dialog', { name: 'New Business Area' })
  await dialog.getByLabel('Name').fill('Billing')
  await dialog.getByRole('button', { name: 'Add area' }).click()
  await expect(dialog).toBeHidden()

  await page.getByRole('link', { name: 'New requirement' }).click()
  await expect(page.getByRole('heading', { name: 'New Business Requirement' })).toBeVisible()
  await choose(page, 'Business Area', 'Billing')
  await page.getByLabel('Requirement Reference').fill('FIN-7')
  await page.getByLabel('Title').fill('Issue invoices')
  await choose(page, 'Business Priority', 'Essential')
  await page.getByRole('button', { name: 'Add criterion' }).click()
  await page.getByRole('textbox', { name: 'Criterion 1' }).fill('An invoice is emailed')
  await page.getByRole('button', { name: 'Add criterion' }).click()
  await page.getByRole('textbox', { name: 'Criterion 2' }).fill('It can be downloaded')
  await criterion(page, 2).getByRole('checkbox', { name: 'Mandatory' }).uncheck()
  await page.getByRole('button', { name: 'Create requirement' }).click()

  await expect(page.getByRole('heading', { name: 'Issue invoices' })).toBeVisible()
  const criteria = page.getByRole('list', { name: 'Acceptance Criteria' }).getByRole('listitem')
  await expect(criteria).toHaveText([
    /An invoice is emailed\s*Mandatory/,
    /It can be downloaded\s*Optional/,
  ])

  await page.getByRole('link', { name: 'All requirements' }).click()
  await page.getByRole('searchbox', { name: 'Reference or title' }).fill('fin-7')
  await page.getByRole('link', { name: 'Issue invoices' }).click()
  await page.getByRole('link', { name: 'Edit' }).click()
  await page.getByLabel('Title').fill('Send invoices')
  await page.getByRole('button', { name: 'Save changes' }).click()

  await expect(page.getByRole('heading', { name: 'Send invoices' })).toBeVisible()
  await expect(page.getByText('FIN-7', { exact: true })).toBeVisible()

  await page.getByRole('link', { name: 'All requirements' }).click()
  await page.getByRole('link', { name: 'New requirement' }).click()
  await choose(page, 'Business Area', 'Billing')
  await page.getByLabel('Requirement Reference').fill('fin-7')
  await page.getByLabel('Title').fill('Another one')
  await choose(page, 'Business Priority', 'Desirable')
  await page.getByRole('button', { name: 'Create requirement' }).click()
  await expect(page.getByText('This Project already has that reference').first()).toBeVisible()
})

test('a viewer reads the library but changes nothing', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const api = `/api/v1/projects/${project.id}`
  const area = await adminApi.post(`${api}/business-areas`, { data: { name: 'Billing' } })
  const { id: businessAreaId } = await area.json()
  const created = await adminApi.post(`${api}/business-requirements`, {
    data: { businessAreaId, title: 'Issue invoices', priority: 'important' },
  })
  expect(created.status(), await created.text()).toBe(201)
  const { id } = await created.json()

  const library = `/projects/${project.id}/user-acceptance/requirements`
  const page = await signIn('viewer', `/projects/${project.id}/user-acceptance`)
  await expect(page).toHaveURL(new RegExp(`${library}$`))
  await expect(row(page, 'Issue invoices')).toContainText('Important')
  for (const name of ['New requirement', 'New Business Area', 'Rename Billing']) {
    await expect(page.getByLabel(name).or(page.getByText(name, { exact: true }))).toHaveCount(0)
  }

  await page.getByRole('link', { name: 'Issue invoices' }).click()
  await expect(page.getByRole('heading', { name: 'Issue invoices' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Edit' })).toHaveCount(0)
  for (const path of [`${library}/new`, `${library}/${id}/edit`]) {
    await page.goto(path)
    await expect(page.getByText('You do not have access to this page')).toBeVisible()
  }
})
