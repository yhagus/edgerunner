import { unwrap } from '~/api/api-client'

/** Loads which branch of each Tracked Repository a Target Environment of the open Project stands for. */
export function useBranchMappings(environmentId: string) {
  const api = useApi()
  const path = { projectId: useProject().value.id, environmentId }
  const {
    data: mappings,
    error,
    refresh,
  } = useAsyncData(`branch-mappings-${environmentId}`, () =>
    unwrap(
      api.GET('/api/v1/projects/{projectId}/target-environments/{environmentId}/branch-mappings', {
        params: { path },
      }),
    ),
  )
  return { mappings, error, refresh: () => refresh() }
}
