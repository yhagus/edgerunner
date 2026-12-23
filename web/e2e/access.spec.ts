import { randomUUID } from 'node:crypto'
import { createAccount, newAccount } from './support/accounts'
import { expect, test } from './support/test'

test('shows a viewer no administration', async ({ signIn }) => {
  const page = await signIn('viewer')
  const navigation = page.getByRole('navigation', { name: 'Main' })

  await expect(navigation.getByRole('link', { name: 'Login Sessions' })).toBeVisible()
  await expect(navigation.getByRole('link', { name: 'Users' })).toBeHidden()
  await expect(navigation.getByRole('link', { name: 'Roles' })).toBeHidden()

  await page.goto('/admin/users')
  await expect(page.getByText('You do not have access to this page')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Create user' })).toBeHidden()
  await expect(navigation).toBeVisible()
})

test('shows an administrator every section', async ({ signIn }) => {
  const page = await signIn('admin')
  const navigation = page.getByRole('navigation', { name: 'Main' })

  await expect(page).toHaveURL('/admin/users')
  await expect(navigation.getByRole('link')).toHaveText([
    'Users',
    'Roles',
    'MCP Catalog',
    'Login Sessions',
    'Agent Profile',
  ])
  await navigation.getByRole('link', { name: 'Roles' }).click()
  await page.getByRole('button', { name: 'Viewer' }).click()
  await expect(page.getByRole('region', { name: 'Viewer' })).toContainText('Projects')
})

test('hides write actions from a role that may only read users', async ({ adminApi, signIn }) => {
  const roleName = `auditor-${randomUUID().slice(0, 8)}`
  const created = await adminApi.post('/api/v1/roles', {
    data: { name: roleName, description: 'Reads accounts', permissions: ['users:read'] },
  })
  expect(created.status()).toBe(201)
  const auditor = await createAccount(adminApi, newAccount('Agus Auditor'), roleName)

  const page = await signIn(auditor, '/admin/users')

  await expect(page.getByRole('row').filter({ hasText: 'admin@e2e.test' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Create user' })).toBeHidden()
  await expect(page.getByRole('button', { name: /^Actions for/ })).toHaveCount(0)
})

test('offers to try again while the server cannot be reached', async ({ page }) => {
  await page.route('**/api/v1/auth/refresh', (route) => route.abort())
  await page.goto('/')
  await expect(page.getByText('The server cannot be reached')).toBeVisible()

  await page.unroute('**/api/v1/auth/refresh')
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('heading', { name: 'Sign in' })).toBeVisible()
})
