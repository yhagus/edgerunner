import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import { roleAccounts } from './accounts'
import type { Account } from './accounts'
import { changeDatabase, workerDatabase } from './database'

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
  await shareProject(created.id, roleAccounts.qa_engineer, roleAccounts.viewer)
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

/** Makes accounts, none of them its owner, members of a Project of this worker's server. */
export async function shareProject(projectId: string, ...accounts: Account[]) {
  const emails = accounts.map(({ email }) => `'${email}'`).join(', ')
  const output = await changeDatabase(
    workerDatabase(),
    `INSERT INTO project_members (project_id, user_id)
     SELECT projects.id, users.id FROM projects, users
     WHERE projects.id = '${projectId}' AND users.email IN (${emails})
       AND users.id IS DISTINCT FROM projects.owner_id`,
  )
  expect(output).toBe(`INSERT 0 ${accounts.length}`)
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
