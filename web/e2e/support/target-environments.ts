import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'

type Schemas = components['schemas']

/** Creates a Target Environment through the API, with a unique name unless one is given. */
export async function createTargetEnvironment(
  adminApi: APIRequestContext,
  projectId: string,
  environment: Schemas['TargetEnvironmentServiceCreateTargetEnvironmentBody'] = {},
): Promise<Schemas['TargetEnvironmentView']> {
  const data = {
    name: `environment-${randomUUID().slice(0, 8)}`,
    webBaseUrl: 'https://dev.acme.test',
    apiBaseUrl: 'https://api.dev.acme.test',
    ...environment,
  }
  const path = `/api/v1/projects/${projectId}/target-environments`
  const created = await adminApi.post(path, { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/** Maps a branch through the API. It need not exist in the synced repository. */
export async function mapBranch(
  adminApi: APIRequestContext,
  { projectId, id }: Schemas['TargetEnvironmentView'],
  repositoryId: string,
  branch: string,
) {
  const path = `/api/v1/projects/${projectId}/target-environments/${id}/branch-mappings/${repositoryId}`
  const mapped = await adminApi.put(path, { data: { branch } })
  expect(mapped.status(), await mapped.text()).toBe(200)
}

/** Stores an Environment Secret through the API. */
export async function createSecret(
  adminApi: APIRequestContext,
  { projectId, id }: Schemas['TargetEnvironmentView'],
  key: string,
) {
  const path = `/api/v1/projects/${projectId}/target-environments/${id}/secrets`
  const created = await adminApi.post(path, { data: { key, value: 'e2e-only-secret' } })
  expect(created.status(), await created.text()).toBe(201)
}
