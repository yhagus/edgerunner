import type { APIRequestContext, Page } from '@playwright/test'
import { createProject } from './support/projects'
import { createQaAsset } from './support/qa-assets'
import { createTargetEnvironment } from './support/target-environments'
import { expect, test } from './support/test'

const checkout = 'tests/browser/checkout.spec.ts'
const cart = 'tests/api/cart.spec.ts'
const search = 'tests/browser/search.spec.ts'

function code(title: string, tags: string): string {
  return `import { test } from '@playwright/test'\ntest('${title}', { tag: [${tags}] }, async () => {})\n`
}

/** A Project whose Test Specs belong to no Scenario, beside those of every new Project. */
async function createTaggedProject(adminApi: APIRequestContext) {
  const project = await createProject(adminApi)
  await createTargetEnvironment(adminApi, project.id)
  await createQaAsset(adminApi, project.id, checkout, code('pays', "'@regression', '@shop'"))
  await createQaAsset(adminApi, project.id, cart, code('adds an item', "'@regression'"))
  await createQaAsset(adminApi, project.id, search, code('finds an item', "'@shop'"))
  return project
}

function testSpecs(page: Page) {
  return page.getByRole('list', { name: 'Test Specs', exact: true })
}

async function chooseTag(page: Page, tag: string) {
  await page.getByRole('button', { name: 'Tags of the Test Specs' }).click()
  await page.getByRole('option', { name: tag }).click()
  await page.keyboard.press('Escape')
}

test('narrows the Test Specs down to a slice and runs it', async ({ adminApi, signIn }) => {
  const project = await createTaggedProject(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}/qa-assets`)
  await page.getByRole('link', { name: 'Test Specs', exact: true }).click()

  const item = testSpecs(page).getByRole('listitem', { name: checkout })
  await expect(item).toContainText('Browser')
  await expect(item).toContainText('1 test')
  await expect(item).toContainText('@regression')
  await expect(item).toContainText('@shop')

  await chooseTag(page, '@regression')
  await expect(testSpecs(page).getByRole('heading')).toHaveText([cart, checkout])
  await page.getByRole('combobox', { name: 'Kind' }).click()
  await page.getByRole('option', { name: 'API' }).click()
  await expect(testSpecs(page).getByRole('heading')).toHaveText([cart])
  await page.reload()
  await expect(testSpecs(page).getByRole('heading')).toHaveText([cart])
  await page.getByRole('button', { name: 'Run these tests' }).click()
  await expect(page.getByRole('radio', { name: /^API only/ })).toBeChecked()
  await page.getByRole('button', { name: 'Start Test Run' }).click()
  await expect(page.getByRole('heading', { name: 'Tests tagged @regression' })).toBeVisible()

  // No mode means only the browser tests, so the Test Run has to name them.
  await page.goto(`/projects/${project.id}/qa-assets/test-specs?kind=browser&tag=@shop`)
  await expect(testSpecs(page).getByRole('heading')).toHaveText([checkout, search])
  await page.getByRole('searchbox', { name: 'Text' }).fill('finds AN item')
  await expect(testSpecs(page).getByRole('heading')).toHaveText([search])
  await page.getByRole('button', { name: 'Run these tests' }).click()
  await expect(page.getByRole('list', { name: 'Chosen Test Specs' })).toHaveText(search)
  await expect(page.getByRole('main').getByText('@shop', { exact: true })).toBeVisible()
})

test('suggests tags, and chooses Test Specs by their tags', async ({ adminApi, signIn }) => {
  const project = await createTaggedProject(adminApi)
  const page = await signIn('qa_engineer', `/projects/${project.id}/test-runs/new`)

  await page.getByLabel('Tags').fill('regr')
  await page.getByRole('option', { name: '@regression' }).click()
  await page.getByLabel('Tags').fill('checkout-only')
  await page.getByLabel('Tags').press('Enter')
  // What is typed counts without Enter too.
  await page.getByLabel('Tags').fill('smo')
  await page.getByLabel('Retries').click()
  for (const tag of ['@regression', '@checkout-only', '@smo']) {
    await expect(page.getByRole('main').getByText(tag, { exact: true })).toBeVisible()
  }

  await page.getByRole('button', { name: 'Choose Test Specs' }).click()
  const picker = page.getByRole('dialog', { name: 'Choose Test Specs' })
  await expect(picker.getByRole('listitem').filter({ hasText: /^search\.spec\.ts/ })).toHaveText(
    'search.spec.ts@shop',
  )
  await chooseTag(page, '@regression')
  await expect(picker.getByRole('checkbox')).toHaveCount(2)
  await picker.getByRole('checkbox', { name: checkout }).check()
  await picker.getByRole('button', { name: 'Done' }).click()
  await expect(page.getByRole('list', { name: 'Chosen Test Specs' })).toHaveText(checkout)
})

test('lets a viewer read Test Specs only', async ({ adminApi, signIn }) => {
  const project = await createProject(adminApi)
  const page = await signIn('viewer', `/projects/${project.id}/qa-assets/test-specs?tag=@smoke`)

  await expect(testSpecs(page).getByRole('listitem').first()).toContainText('@smoke')
  await expect(page.getByRole('button', { name: /^Run/ })).toHaveCount(0)
  await expect(page.getByRole('link', { name: /^Run/ })).toHaveCount(0)
})
