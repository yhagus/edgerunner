import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads and decides what the agent suggested for User Acceptance in the open Project. */
export function useAcceptanceImports() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-imports'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listImports: (query: { page: number; limit: number; chatThreadId?: string }) =>
      unwrap(api.GET(base, { params: { path: { projectId }, query } })),
    readImport: (id: string) => unwrap(api.GET(`${base}/{id}`, { params: { path: pathOf(id) } })),
    applyImport: (id: string, body: Schemas['AcceptanceImportServiceApplyAcceptanceImportBody']) =>
      unwrap(api.POST(`${base}/{id}/apply`, { params: { path: pathOf(id) }, body })),
    rejectSuggestions: (id: string, suggestionIds: string[]) =>
      unwrap(
        api.POST(`${base}/{id}/reject`, {
          params: { path: pathOf(id) },
          body: { suggestionIds },
        }),
      ),
  }
}
