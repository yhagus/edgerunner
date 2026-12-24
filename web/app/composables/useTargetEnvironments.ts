import { unwrap } from '~/api/api-client'

/** The Target Environments of the open Project, to choose one. */
export function useTargetEnvironments() {
  const api = useApi()
  const projectId = useProject().value.id
  const { data: environments, error } = useAsyncData(`environment-choices-${projectId}`, () =>
    unwrap(
      api.GET('/api/v1/projects/{projectId}/target-environments', {
        params: { path: { projectId } },
      }),
    ),
  )
  return { environments, error }
}
