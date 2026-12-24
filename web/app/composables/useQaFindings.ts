import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

export interface QaFindingFilter {
  severity?: string
  status?: string
  /** A part of the title. */
  search?: string
}

/** Reads, changes and exports the QA Findings of the open Project. */
export function useQaFindings() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/qa-findings'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listFindings: (query: QaFindingFilter & { page: number; limit: number }) =>
      unwrap(api.GET(base, { params: { path: { projectId }, query } })),
    readFinding: (id: string) => unwrap(api.GET(`${base}/{id}`, { params: { path: pathOf(id) } })),
    createFinding: (body: Schemas['QaFindingServiceCreateQaFindingBody']) =>
      unwrap(api.POST(base, { params: { path: { projectId } }, body })),
    updateFinding: (id: string, body: Schemas['QaFindingServiceUpdateQaFindingBody']) =>
      unwrap(api.PATCH(`${base}/{id}`, { params: { path: pathOf(id) }, body })),
    deleteFinding: (id: string) => api.DELETE(`${base}/{id}`, { params: { path: pathOf(id) } }),
    /** Returns the finding as a bug report in Markdown. */
    exportFinding: (id: string) =>
      unwrap(api.GET(`${base}/{id}/export`, { params: { path: pathOf(id) } })),
  }
}
