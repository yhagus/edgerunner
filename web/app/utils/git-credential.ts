import type { Schemas } from '~/api/api-client'

export type GitCredential = Schemas['GitCredentialView']

/** Says what a Git Credential is, to tell apart those with similar names. */
export function describeGitCredential({ kind, host }: GitCredential): string {
  return kind === 'ssh_key' ? 'SSH key' : `Access token for ${host}`
}
