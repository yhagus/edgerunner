import { generateKeyPairSync, randomUUID } from 'node:crypto'
import { expect } from '@playwright/test'
import type { APIRequestContext } from '@playwright/test'
import type { components } from '../../app/api/schema.gen'

type Schemas = components['schemas']

/** The host of the Git Credentials that no test needs to work: it does not exist. */
export const unreachableGitHost = 'git.invalid'

/** Generates an SSH key as a user would paste it. */
export function newPrivateKey(): string {
  const { privateKey } = generateKeyPairSync('ed25519')
  return privateKey.export({ type: 'pkcs8', format: 'pem' }).toString()
}

/** Stores a Git Credential with a unique name through the API, by default an access token. */
export async function createGitCredential(
  adminApi: APIRequestContext,
  credential: Schemas['CreateGitCredentialRequest'] = {
    kind: 'https_token',
    host: unreachableGitHost,
    secret: 'e2e-only-token',
  },
): Promise<Schemas['GitCredentialView']> {
  const data = { name: `Credential ${randomUUID().slice(0, 8)}`, ...credential }
  const created = await adminApi.post('/api/v1/git-credentials', { data })
  expect(created.status(), await created.text()).toBe(201)
  return created.json()
}
