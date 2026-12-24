import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads, saves and deletes the Browser Auth States of the open Project. */
export function useBrowserAuthStates() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/target-environments/{environmentId}/auth-states'

  return {
    listAuthStates: (environmentId: string) =>
      unwrap(api.GET(base, { params: { path: { projectId, environmentId } } })),
    /** Saves the session of the browser of a live Test Run, for its Target Environment. */
    saveAuthState: (
      testRunId: string,
      body: Schemas['BrowserAuthStateServiceCreateBrowserAuthStateBody'],
    ) =>
      unwrap(
        api.POST('/api/v1/projects/{projectId}/test-runs/{testRunId}/auth-states', {
          params: { path: { projectId, testRunId } },
          body,
        }),
      ),
    async deleteAuthState({ environmentId, id }: BrowserAuthState) {
      await api.DELETE(`${base}/{id}`, { params: { path: { projectId, environmentId, id } } })
    },
  }
}
