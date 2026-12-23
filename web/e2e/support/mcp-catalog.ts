import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'

type Schemas = components['schemas']

/** Adds an enabled MCP Catalog entry with a unique name through the API. */
export async function createCatalogEntry(
  adminApi: APIRequestContext,
  entry: Schemas['CreateMcpCatalogEntryRequest'] = {},
): Promise<Schemas['McpCatalogEntryView']> {
  const data = { name: `server-${randomUUID().slice(0, 8)}`, command: 'e2e-server', ...entry }
  const created = await adminApi.post('/api/v1/mcp-catalog', { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}
