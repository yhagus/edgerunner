import { unwrap } from '~/api/api-client'

/** The team's Git Credentials, or none for a user who may not see them. */
export function useGitCredentials() {
  const api = useApi()
  const { can } = usePermissions()
  return useAsyncData(
    'git-credentials',
    async (): Promise<GitCredential[]> =>
      can('git_credentials:read') ? unwrap(api.GET('/api/v1/git-credentials')) : [],
    { default: () => [] },
  )
}
