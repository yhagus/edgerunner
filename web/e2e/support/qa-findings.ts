import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'

type Schemas = components['schemas']

/** Creates a QA Finding through the API, as the administrator. */
export async function createQaFinding(
  adminApi: APIRequestContext,
  projectId: string,
  finding: Schemas['QaFindingServiceCreateQaFindingBody'] = {},
): Promise<Schemas['QaFindingView'] & { path: string }> {
  const data = { title: 'The total is wrong', severity: 'high', ...finding }
  const created = await adminApi.post(`/api/v1/projects/${projectId}/qa-findings`, { data })
  expect(created.status(), await created.text()).toBe(201)
  const view: Schemas['QaFindingView'] = await created.json()
  return { ...view, path: `/projects/${projectId}/qa-findings/${view.id}` }
}
