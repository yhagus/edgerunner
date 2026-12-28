import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext, Locator, Page } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import { roleAccounts } from './accounts'
import type { Account } from './accounts'

type Schemas = components['schemas']

/**
 * Creates a Project with a unique name through the API, and shares it with the
 * QA engineer and the viewer of `roleAccounts`. Other accounts need `shareProject`.
 */
export async function createProject(
  adminApi: APIRequestContext,
  project: Schemas['CreateProjectRequest'] = {},
): Promise<Schemas['ProjectView']> {
  const created = await createPrivateProject(adminApi, project)
  await shareProject(adminApi, created.id, roleAccounts.qa_engineer, roleAccounts.viewer)
  return created
}

/** Creates a Project with a unique name through the API. Only its creator is in it. */
export async function createPrivateProject(
  api: APIRequestContext,
  project: Schemas['CreateProjectRequest'] = {},
): Promise<Schemas['ProjectView']> {
  const id = randomUUID().slice(0, 8)
  const data = { name: `Project ${id}`, slug: `project-${id}`, ...project }
  const created = await api.post('/api/v1/projects', { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/** Invites accounts to a Project, on behalf of its owner. */
export async function shareProject(
  ownerApi: APIRequestContext,
  projectId: string,
  ...accounts: Account[]
) {
  const path = `/api/v1/projects/${projectId}`
  for (const { email } of accounts) {
    const found = await ownerApi.get(`${path}/invitable-users`, { params: { search: email } })
    expect(found.status(), await found.text()).toBe(200)
    const users: Schemas['InvitableUser'][] = await found.json()
    const userId = users.find((user) => user.email === email)?.id
    const invited = await ownerApi.post(`${path}/members`, { data: { userId } })
    expect(invited.status(), await invited.text()).toBe(201)
  }
}

/** Removes an account from a Project, on behalf of its owner. */
export async function removeMember(
  ownerApi: APIRequestContext,
  projectId: string,
  { email }: Account,
) {
  const path = `/api/v1/projects/${projectId}/members`
  const members: Schemas['ProjectMemberView'][] = await (await ownerApi.get(path)).json()
  const userId = members.find((member) => member.email === email)?.user.id
  const removed = await ownerApi.delete(`${path}/${userId}`)
  expect(removed.status(), await removed.text()).toBe(204)
}

/** The entry of a Project on `/projects`. */
export function projectCard(page: Page, name: string): Locator {
  return page
    .getByRole('list', { name: 'Projects' })
    .getByRole('listitem')
    .filter({ hasText: name })
}

/** The entry of a user on the Members page of a Project. */
export function memberRow(page: Page, name: string): Locator {
  return page.getByRole('list', { name: 'Members' }).getByRole('listitem').filter({ hasText: name })
}

/** Registers a Tracked Repository through the API and waits until its first sync is done. */
export async function createSyncedRepository(
  adminApi: APIRequestContext,
  projectId: string,
  remoteUrl: string,
): Promise<Schemas['TrackedRepositoryView']> {
  const path = `/api/v1/projects/${projectId}/tracked-repositories`
  const data = { name: `repository-${randomUUID().slice(0, 8)}`, remoteUrl }
  const created = await adminApi.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
  let repository: Schemas['TrackedRepositoryView'] = await created.json()
  await expect(async () => {
    repository = await (await adminApi.get(`${path}/${repository.id}`)).json()
    expect(repository.syncStatus, repository.syncError?.message).toBe('synced')
  }).toPass({ timeout: 15_000, intervals: [100] })
  return repository
}

/** Fetches what changed in the remote of a Tracked Repository, and waits until that is done. */
export async function syncRepository(
  adminApi: APIRequestContext,
  { projectId, id }: Pick<Schemas['TrackedRepositoryView'], 'projectId' | 'id'>,
) {
  const path = `/api/v1/projects/${projectId}/tracked-repositories/${id}`
  const synced = await adminApi.post(`${path}/sync`, { data: {} })
  expect(synced.ok(), await synced.text()).toBe(true)
  await expect.poll(async () => (await (await adminApi.get(path)).json()).syncStatus).toBe('synced')
}
