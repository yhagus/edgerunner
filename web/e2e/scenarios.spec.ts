import type { Page } from '@playwright/test'
import { createProject } from './support/projects'
import { createQaAsset } from './support/qa-assets'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

function scenarioItem(page: Page, name: string) {
  return page.getByRole('list', { name: 'Scenarios' }).getByRole('listitem', { name })
}

const checkout = `# Checkout

Implemented by \`tests/browser/checkout.spec.ts\` and \`tests/api/checkout.spec.ts\`.

## Cases

### A customer pays by card (positive)

### An expired card is refused (negative)

### The cart is empty
`

test('leads from a filtered Scenario to its Test Spec and to a Test Run', async ({
  adminApi,
  signIn,
}) => {
  const project = await createProject(adminApi)
  await createTargetEnvironment(adminApi, project.id)
  await createQaAsset(adminApi, project.id, 'scenarios/checkout.md', checkout)
  await createQaAsset(
    adminApi,
    project.id,
    'tests/browser/checkout.spec.ts',
    "import { test } from '@playwright/test'\ntest('pays', { tag: ['@regression', '@shop'] }, async () => {})\n",
  )
  const page = await signIn('qa_engineer', `/projects/${project.id}/qa-assets`)
  await page.getByRole('link', { name: 'Scenarios', exact: true }).click()

  // Every new Project has this one.
  await expect(scenarioItem(page, 'Availability')).toContainText('The API answers')
  const item = scenarioItem(page, 'Checkout')
  await expect(item).toContainText('NegativeAn expired card is refused')
  await expect(item).toContainText('UnclassifiedThe cart is empty')
  await expect(item).toContainText('Some cases have no classification')
  await expect(item).toContainText('tests/api/checkout.spec.ts does not exist yet')

  await page.getByRole('button', { name: 'Tags of the Test Specs' }).click()
  await page.getByRole('option', { name: '@regression' }).click()
  await page.keyboard.press('Escape')
  await expect(scenarioItem(page, 'Availability')).toHaveCount(0)
  await expect(item).toContainText('@shop')
  await page.getByRole('combobox', { name: 'Classification' }).click()
  await page.getByRole('option', { name: 'Security' }).click()
  await expect(page.getByText('No Scenario matches')).toBeVisible()
  await page.getByRole('combobox', { name: 'Classification' }).click()
  await page.getByRole('option', { name: 'Negative' }).click()
  await page.getByRole('searchbox', { name: 'Text' }).fill('EXPIRED card')
  await expect(page).toHaveURL(/search=EXPIRED/)
  await page.reload()
  await expect(page.getByRole('searchbox', { name: 'Text' })).toHaveValue('EXPIRED card')
  await expect(page.getByRole('list', { name: 'Scenarios' }).getByRole('heading')).toHaveText([
    'Checkout',
  ])

  await item.getByRole('link', { name: 'Run the Test Specs of Checkout' }).click()
  await expect(page.getByRole('heading', { name: 'New Test Run' })).toBeVisible()
  await expect(page.getByRole('main').getByText('@regression', { exact: true })).toBeVisible()
  await page.goBack()
  await item.getByRole('link', { name: 'tests/browser/checkout.spec.ts' }).click()
  await expect(
    page.getByRole('textbox', { name: 'Source of tests/browser/checkout.spec.ts' }),
  ).toContainText('@regression')
})

test('explains how to write the first Scenario', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const file = `/api/v1/projects/${project.id}/qa-assets/file`
  const params = { path: 'scenarios/availability.md' }
  const { sha } = await (await adminApi.get(file, { params })).json()
  const deleted = await adminApi.delete(file, { params: { ...params, version: sha } })
  expect(deleted.ok(), await deleted.text()).toBe(true)

  const page = await signIn('qa_engineer', `/projects/${project.id}/qa-assets/scenarios`)
  await page.getByRole('link', { name: 'Write a Scenario' }).click()
  await expect(page.getByLabel('Path')).toHaveValue('scenarios/')
  await page.getByLabel('Path').fill('scenarios/login.md')
  await page
    .getByRole('textbox', { name: 'Content of the new file' })
    .fill('# Login\n\n## Rejects a wrong password (security)\n')
  await page.getByRole('button', { name: 'Create file' }).click()
  // The new file opens once it is saved, which would undo leaving before that.
  await expect(page).toHaveURL(/path=scenarios(\/|%2F)login\.md/)
  await page.getByRole('link', { name: 'Scenarios', exact: true }).click()
  await expect(scenarioItem(page, 'Login')).toContainText('SecurityRejects a wrong password')
})

test('lets a viewer read Scenarios only', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const page = await signIn('viewer', `/projects/${project.id}/qa-assets/scenarios`)

  await expect(scenarioItem(page, 'Availability')).toContainText('@smoke')
  await expect(page.getByRole('link', { name: 'New Scenario' })).toHaveCount(0)
  await expect(page.getByRole('link', { name: /^Run/ })).toHaveCount(0)
})
