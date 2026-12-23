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
