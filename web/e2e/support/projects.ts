import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'

type Schemas = components['schemas']

/** Creates a Project with a unique name through the API. */
export async function createProject(
  adminApi: APIRequestContext,
  project: Schemas['CreateProjectRequest'] = {},
): Promise<Schemas['ProjectView']> {
  const id = randomUUID().slice(0, 8)
  const data = { name: `Project ${id}`, slug: `project-${id}`, ...project }
  const created = await adminApi.post('/api/v1/projects', { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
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
