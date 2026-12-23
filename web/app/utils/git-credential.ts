import * as v from 'valibot'
import type { Schemas } from '~/api/api-client'

export type GitCredential = Schemas['GitCredentialView']
export type GitCredentialKind = 'https_token' | 'ssh_key'

/** Says what a Git Credential is, to tell apart those with similar names. */
export function describeGitCredential({ kind, host }: GitCredential): string {
  return kind === 'ssh_key' ? 'SSH key' : `Access token for ${host}`
}

// The API's limits, see api/project/v1/git_credential.proto.
const secretLength = 16_384
const usernamePattern = /^[A-Za-z0-9._@+-]{0,100}$/

// The API checks that a host, token or key is usable and words the refusal.
const hostSchema = v.pipe(
  v.string(),
  v.trim(),
  v.regex(/^[^/@\s]+$/, 'Enter only the host, such as github.com'),
)

const usernameSchema = v.pipe(
  v.string(),
  v.trim(),
  v.regex(usernamePattern, 'Use at most 100 letters, digits and . _ @ + -'),
)

function secretSchema(missingMessage: string) {
  return v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty(missingMessage),
    v.maxLength(secretLength, `Use at most ${secretLength} characters`),
  )
}

/** Checks the form for a kind. Without `secretRequired`, an empty secret keeps the saved one. */
export function gitCredentialSchema(kind: GitCredentialKind, secretRequired: boolean) {
  const secret = secretSchema(kind === 'ssh_key' ? 'Paste the private key' : 'Enter the token')
  return v.object({
    name: nameSchema,
    // An SSH key works for any host and takes its user from the remote URL.
    host: kind === 'ssh_key' ? v.string() : hostSchema,
    username: kind === 'ssh_key' ? v.string() : usernameSchema,
    secret: secretRequired ? secret : v.union([v.literal(''), secret]),
  })
}

export type GitCredentialInput = v.InferOutput<ReturnType<typeof gitCredentialSchema>>
