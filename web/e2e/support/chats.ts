import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import { createProject } from './projects'
import { createTargetEnvironment } from './target-environments'

type Schemas = components['schemas']

/** Creates a shared Auth Profile through the API, with a unique name. */
export async function createSharedAuthProfile(
  adminApi: APIRequestContext,
): Promise<Schemas['AuthProfileView']> {
  const data = {
    name: `Gateway ${randomUUID().slice(0, 8)}`,
    baseUrl: 'https://gateway.example.com',
    authToken: `sk-e2e-${randomUUID()}`,
    allowedModels: ['claude-sonnet', 'claude-haiku'],
    defaultModel: 'claude-sonnet',
  }
  const created = await adminApi.post('/api/v1/auth-profiles/shared', { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/** Creates a Chat Thread through the API, as the administrator. */
export async function createChatThread(
  adminApi: APIRequestContext,
  { projectId, id }: Schemas['TargetEnvironmentView'],
  title: string,
): Promise<Schemas['ChatThreadView']> {
  const path = `/api/v1/projects/${projectId}/chat-threads`
  const created = await adminApi.post(path, { data: { title, targetEnvironmentId: id } })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/** Creates a Project with everything that a prompt needs, and an empty Chat Thread. */
export async function createChatStage(adminApi: APIRequestContext) {
  const project = await createProject(adminApi)
  const environment = await createTargetEnvironment(adminApi, project.id, { name: 'dev' })
  const [authProfile, thread] = await Promise.all([
    createSharedAuthProfile(adminApi),
    createChatThread(adminApi, environment, 'Cart review'),
  ])
  const apiPath = `/api/v1/projects/${project.id}/chat-threads/${thread.id}`
  return {
    project,
    environment,
    authProfile,
    thread,
    path: `/projects/${project.id}/chat/${thread.id}`,
    apiPath,
    /** Sends a prompt, as the administrator unless `api` belongs to someone else. */
    async sendPrompt(prompt: string, api = adminApi): Promise<Schemas['ChatTurnView']> {
      const data = { prompt, authProfileId: authProfile.id }
      const sent = await api.post(`${apiPath}/turns`, { data })
      expect(sent.status(), await sent.text()).toBe(201)
      return sent.json()
    },
    /** Waits until no turn is active any more. */
    async waitUntilIdle() {
      await expect
        .poll(async () => (await (await adminApi.get(apiPath)).json()).activeTurn)
        .toBeNull()
    },
  }
}
