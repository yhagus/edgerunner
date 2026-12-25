import { unwrap } from '~/api/api-client'

/** Loads which branch of each Tracked Repository a Target Environment of the open Project stands for. */
export function useBranchMappings(targetEnvironmentId: string) {
  const api = useApi()
  const path = { projectId: useProject().value.id, targetEnvironmentId }
  const {
    data: mappings,
    error,
    refresh,
  } = useAsyncData(`branch-mappings-${targetEnvironmentId}`, () =>
    unwrap(
      api.GET(
        '/api/v1/projects/{projectId}/target-environments/{targetEnvironmentId}/branch-mappings',
        {
          params: { path },
        },
      ),
    ),
  )
  return { mappings, error, refresh: () => refresh() }
}
