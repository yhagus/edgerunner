import { mkdtemp, mkdir, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'
import { run } from './run'

type Schemas = components['schemas']

function filePath(projectId: string): string {
  return `/api/v1/projects/${projectId}/qa-assets/file`
}

/** Creates a QA Asset through the API, as the administrator. */
export async function createQaAsset(
  adminApi: APIRequestContext,
  projectId: string,
  path: string,
  content: string,
): Promise<Schemas['QaAssetChange']> {
  const created = await adminApi.post(filePath(projectId), { data: { path, content } })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}

/** Replaces the latest version of a QA Asset through the API, as the administrator. */
export async function updateQaAsset(
  adminApi: APIRequestContext,
  projectId: string,
  path: string,
  content: string,
): Promise<Schemas['QaAssetChange']> {
  const { sha: version } = await readQaAsset(adminApi, projectId, path)
  const data = { path, version, content }
  const updated = await adminApi.put(filePath(projectId), { data })
  expect(updated.status(), await updated.text()).toBe(200)
  return updated.json()
}

/** Reads the latest version of a QA Asset through the API. */
export async function readQaAsset(
  adminApi: APIRequestContext,
  projectId: string,
  path: string,
): Promise<Schemas['GetFileResponse']> {
  const answer = await adminApi.get(filePath(projectId), { params: { path } })
  expect(answer.status(), await answer.text()).toBe(200)
  return answer.json()
}

export interface AgentTurn {
  threadId: string
  /** Whose prompt the agent answered. */
  user: { id: string; name: string }
  message: string
  files: Record<string, string>
}

/**
 * Commits files the way the server does after an agent turn, see `text` in
 * internal/gitstore/assets_commit.go. `storage` is `stack.storage`.
 */
export async function commitAgentTurn(storage: string, projectId: string, turn: AgentTurn) {
  const { files, message, threadId, user } = turn
  const work = await mkdtemp(join(storage, 'agent-turn-'))
  const env = {
    ...process.env,
    GIT_CONFIG_GLOBAL: '/dev/null',
    GIT_CONFIG_NOSYSTEM: '1',
    GIT_AUTHOR_NAME: user.name,
    GIT_AUTHOR_EMAIL: `${user.id}@users.invalid`,
    GIT_COMMITTER_NAME: 'QA Web Agent',
    GIT_COMMITTER_EMAIL: 'platform@users.invalid',
  }
  const git = (...args: string[]) => run('git', ['-C', work, ...args], { env })
  await git('clone', '--quiet', '--branch=main', join(storage, 'qa-assets', projectId), '.')
  for (const [path, content] of Object.entries(files)) {
    const file = join(work, path)
    await mkdir(dirname(file), { recursive: true })
    await writeFile(file, content)
  }
  await git('add', '--all')
  const attribution = `Actor-Id: ${user.id}\nChat-Thread-Id: ${threadId}`
  await git('commit', '--quiet', '--message', message, '--message', attribution)
  await git('push', '--quiet', 'origin', 'main')
}
