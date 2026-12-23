import { randomUUID } from 'node:crypto'
import { expect, test } from './support/test'

/** Names and tokens that no other test uses. */
function uniqueValues(name: string) {
  const id = randomUUID().slice(0, 8)
  return { name: `${name} ${id}`, token: `sk-e2e-${randomUUID()}` }
}

test('shares an Auth Profile that engineers can read and viewers cannot', async ({ signIn }) => {
  const { name, token } = uniqueValues('Team gateway')
  const admin = await signIn('admin', '/admin/auth-profiles')
  await admin.getByRole('button', { name: 'Create Auth Profile' }).click()
  const form = admin.getByRole('dialog', { name: 'Create shared Auth Profile' })
  await form.getByLabel('Name').fill(name)
  await form.getByLabel('Base URL').fill('https://gateway.example.com/')
  await form.getByLabel('Auth token').fill(token)
  await form.getByLabel('Allowed models').fill('claude-sonnet')
  await form.getByLabel('Allowed models').press('Enter')
  await form.getByLabel('Allowed models').fill('claude-haiku')
  await form.getByRole('button', { name: 'Create' }).click()

  const row = admin.getByRole('row').filter({ hasText: name })
  await expect(row).toContainText('https://gateway.example.com')
  await expect(row).toContainText('claude-haiku')
  await expect(row).toContainText('claude-sonnet (default)')

  const engineer = await signIn('qa_engineer')
  await engineer.getByRole('link', { name: 'Shared Auth Profiles' }).click()
  await expect(engineer.getByRole('row').filter({ hasText: name })).toBeVisible()
  await expect(engineer.getByRole('button', { name: 'Create Auth Profile' })).toBeHidden()
  await expect(engineer.getByRole('button', { name: /^Actions for/ })).toHaveCount(0)

  const viewer = await signIn('viewer', '/admin/auth-profiles')
  await expect(viewer.getByText('You do not have access to this page')).toBeVisible()
  await expect(viewer.getByRole('link', { name: /Auth Profiles/ })).toHaveCount(0)
})
