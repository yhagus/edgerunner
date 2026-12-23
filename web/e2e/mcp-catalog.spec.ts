import { randomUUID } from 'node:crypto'
import type { Page } from '@playwright/test'
import { createCatalogEntry } from './support/mcp-catalog'
import { expect, test } from './support/test'

function entryRow(page: Page, name: string) {
  return page.getByRole('row').filter({ hasText: name })
}

async function chooseAction(page: Page, name: string, action: string) {
  await page.getByRole('button', { name: `Actions for ${name}` }).click()
  await page.getByRole('menuitem', { name: action }).click()
}

test('adds an entry whose parameters can be changed later', async ({ signIn }) => {
  const name = `tracker-${randomUUID().slice(0, 8)}`
  const page = await signIn('admin', '/admin/mcp-catalog')
  await page.getByRole('button', { name: 'Add entry' }).first().click()
  const form = page.getByRole('dialog', { name: 'Add MCP Catalog entry' })
  await form.getByLabel('Name', { exact: true }).fill(name)
  await form.getByLabel('Command').fill('issue-tracker')
  await form.getByLabel('Description', { exact: true }).fill('Reads and files issues')
  await form.getByRole('button', { name: 'Add parameter' }).click()
  const token = form.getByRole('group', { name: 'Parameter 1' })
  await token.getByLabel('Name').fill('API_TOKEN')
  await token.getByRole('checkbox', { name: 'Required' }).check()
  await token.getByLabel('Default value').fill('visible to everyone')
  await token.getByRole('checkbox', { name: 'Secret' }).check()
  await expect(token.getByLabel('Default value')).toHaveCount(0)
  await form.getByRole('button', { name: 'Add entry' }).click()

  const row = entryRow(page, name)
  await expect(row).toContainText('issue-tracker')
  await expect(row).toContainText('Enabled')

  await chooseAction(page, name, 'Edit')
  const edit = page.getByRole('dialog', { name: `Edit ${name}` })
  await expect(edit.getByLabel('Command')).toHaveCount(0)
  await expect(edit.getByRole('group', { name: 'Parameter 1' }).getByLabel('Name')).toHaveValue(
    'API_TOKEN',
  )
  await edit.getByRole('button', { name: 'Add parameter' }).click()
  const project = edit.getByRole('group', { name: 'Parameter 2' })
  await project.getByLabel('Name').fill('PROJECT')
  await project.getByLabel('Default value').fill('QA')
  await edit.getByRole('button', { name: 'Remove parameter 1' }).click()
  await edit.getByRole('button', { name: 'Save' }).click()
  await expect(edit).toBeHidden()

  await page.reload()
  await chooseAction(page, name, 'Edit')
  await expect(edit.getByRole('group')).toHaveCount(1)
  await expect(edit.getByLabel('Default value')).toHaveValue('QA')
})

test('explains why an entry is refused and keeps what was entered', async ({
  adminApi,
  signIn,
}) => {
  const { name } = await createCatalogEntry(adminApi)
  const page = await signIn('admin', '/admin/mcp-catalog')
  await page.getByRole('button', { name: 'Add entry' }).first().click()
  const form = page.getByRole('dialog', { name: 'Add MCP Catalog entry' })
  await form.getByLabel('Name', { exact: true }).fill(name)
  await form.getByLabel('Command').fill('npx -y some-package')
  await form.getByRole('button', { name: 'Add entry' }).click()
  await expect(form.getByText('Use lower-case letters, digits and single hyphens')).toBeVisible()

  await form.getByLabel('Command').fill('some-package')
  await form.getByRole('button', { name: 'Add entry' }).click()
  await expect(form.getByRole('alert')).toContainText('already has this name')
  await expect(form.getByLabel('Command')).toHaveValue('some-package')
})

test('disables, enables and deletes an entry', async ({ adminApi, signIn }) => {
  const { name } = await createCatalogEntry(adminApi)
  const page = await signIn('admin', '/admin/mcp-catalog')
  const row = entryRow(page, name)

  await chooseAction(page, name, 'Disable')
  await expect(row).toContainText('Disabled')
  await chooseAction(page, name, 'Enable')
  await expect(row).toContainText('Enabled')
  await chooseAction(page, name, 'Delete')
  const confirmation = page.getByRole('dialog', { name: `Delete ${name}?` })
  await expect(confirmation).toContainText('the values they entered')
  await confirmation.getByRole('button', { name: 'Delete' }).click()

  await expect(row).toHaveCount(0)
})

test('is closed to everyone who cannot change it', async ({ signIn }) => {
  const page = await signIn('qa_engineer')
  await expect(page.getByRole('navigation', { name: 'Main' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'MCP Catalog' })).toHaveCount(0)

  await page.goto('/admin/mcp-catalog')
  await expect(page.getByRole('button', { name: 'Add entry' })).toHaveCount(0)
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
})
