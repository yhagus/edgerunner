import { randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import type { Account } from './accounts'
import { changeDatabase, workerDatabase } from './database'
import { createProject, shareProject } from './projects'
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

/** Creates a Chat Thread through the API. Only the user of `creatorApi` can open it. */
export async function createChatThread(
  creatorApi: APIRequestContext,
  { projectId, id }: Schemas['TargetEnvironmentView'],
  title: string,
): Promise<Schemas['ChatThreadView']> {
  const path = `/api/v1/projects/${projectId}/chat-threads`
  const created = await creatorApi.post(path, { data: { title, targetEnvironmentId: id } })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/**
 * Makes another user the creator of a Chat Thread, which the API never does. It
 * sets up threads from before they were private, in which several users sent turns.
 */
export async function setChatThreadCreator(threadId: string, { email }: Account) {
  const output = await changeDatabase(
    workerDatabase(),
    `UPDATE chat_threads SET created_by = users.id FROM users
     WHERE chat_threads.id = '${threadId}' AND users.email = '${email}'`,
  )
  expect(output).toBe('UPDATE 1')
}

interface ChatStageOptions {
  /** Who creates the Chat Thread, and so the only one who can open it. */
  creatorApi?: APIRequestContext
  /** Who owns the Project. */
  ownerApi?: APIRequestContext
  /** Members of the Project besides those that `createProject` adds. */
  members?: Account[]
}

/**
 * Creates a Project with everything that a prompt needs, and an empty Chat
 * Thread. Both belong to the administrator unless the options say otherwise.
 */
export async function createChatStage(
  adminApi: APIRequestContext,
  { creatorApi = adminApi, ownerApi = adminApi, members = [] }: ChatStageOptions = {},
) {
  const project = await createProject(ownerApi)
  if (members.length > 0) await shareProject(ownerApi, project.id, ...members)
  const environment = await createTargetEnvironment(ownerApi, project.id, { name: 'dev' })
  const [authProfile, thread] = await Promise.all([
    createSharedAuthProfile(adminApi),
    createChatThread(creatorApi, environment, 'Cart review'),
  ])
  const apiPath = `/api/v1/projects/${project.id}/chat-threads/${thread.id}`
  return {
    project,
    environment,
    authProfile,
    thread,
    path: `/projects/${project.id}/chat/${thread.id}`,
    apiPath,
    /** Sends a prompt, as the creator unless `api` belongs to someone else. */
    async sendPrompt(prompt: string, api = creatorApi): Promise<Schemas['ChatTurnView']> {
      const data = { prompt, authProfileId: authProfile.id }
      const sent = await api.post(`${apiPath}/turns`, { data })
      expect(sent.status(), await sent.text()).toBe(201)
      return sent.json()
    },
    /** Waits until no turn is active any more. `api` belongs to the current creator. */
    async waitUntilIdle(api = creatorApi) {
      await expect.poll(async () => (await (await api.get(apiPath)).json()).activeTurn).toBeNull()
    },
  }
}
