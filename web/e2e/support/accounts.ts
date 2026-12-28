import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'

type Schemas = components['schemas']
export type SystemRole = 'admin' | 'qa_engineer' | 'viewer'

export interface Account {
  name: string
  email: string
  password: string
}

const commonPassword = 'e2e-only-password'

/** One account per role that every worker's database starts with. */
export const roleAccounts: Record<SystemRole, Account> = {
  admin: { name: 'Administrator', email: 'admin@e2e.test', password: commonPassword },
  qa_engineer: { name: 'Quinn Engineer', email: 'qa_engineer@e2e.test', password: commonPassword },
  viewer: { name: 'Vera Viewer', email: 'viewer@e2e.test', password: commonPassword },
}

/** Describes an account that no other test uses. */
export function newAccount(name: string): Account {
  return { name, email: `${randomUUID()}@e2e.test`, password: commonPassword }
}

/** Creates an account through the API. `roleName` may name a custom role. */
export async function createAccount(
  adminApi: APIRequestContext,
  account: Account,
  roleName: string,
): Promise<Account> {
  const roleIds = await roleIdsOf(adminApi, roleName)
  const created = await adminApi.post('/api/v1/users', {
    data: { ...account, roleIds, emailVerified: true },
  })
  expect(created.status(), await created.text()).toBe(201)
  return account
}

/** Gives an account another role instead of those it has. */
export async function changeRole(
  adminApi: APIRequestContext,
  { email }: Account,
  roleName: string,
) {
  const roleIds = await roleIdsOf(adminApi, roleName)
  const path = await userPath(adminApi, email)
  const changed = await adminApi.patch(path, { data: { roleIds } })
  expect(changed.ok(), await changed.text()).toBe(true)
}

export async function deactivateAccount(adminApi: APIRequestContext, { email }: Account) {
  const path = await userPath(adminApi, email)
  const deactivated = await adminApi.post(`${path}/deactivate`, { data: {} })
  expect(deactivated.ok(), await deactivated.text()).toBe(true)
}

export async function reactivateAccount(adminApi: APIRequestContext, { email }: Account) {
  const path = await userPath(adminApi, email)
  const reactivated = await adminApi.post(`${path}/reactivate`, { data: {} })
  expect(reactivated.ok(), await reactivated.text()).toBe(true)
}

export async function deleteAccount(adminApi: APIRequestContext, { email }: Account) {
  const deleted = await adminApi.delete(await userPath(adminApi, email))
  expect(deleted.ok(), await deleted.text()).toBe(true)
}

async function userPath(adminApi: APIRequestContext, email: string): Promise<string> {
  const found = await adminApi.get('/api/v1/users', { params: { search: email } })
  const { items }: Schemas['ListUsersResponse'] = await found.json()
  return `/api/v1/users/${items.find((user) => user.email === email)?.id}`
}

async function roleIdsOf(adminApi: APIRequestContext, roleName: string): Promise<string[]> {
  const answer = await adminApi.get('/api/v1/roles')
  const roles: Schemas['RoleView'][] = await answer.json()
  return roles.filter((role) => role.name === roleName).map((role) => role.id)
}

/** Signs in through the API. The context keeps the refresh cookie. */
export async function logIn(
  request: APIRequestContext,
  { email, password }: Account,
): Promise<Schemas['LoginResponse']> {
  const answer = await request.post('/api/v1/auth/login', { data: { email, password } })
  expect(answer.status(), await answer.text()).toBe(200)
  return answer.json()
}
