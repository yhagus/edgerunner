import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Prepares and edits the report drafts of the open Project. */
export function useAcceptanceReports() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reports'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listReports: (query: { reviewId?: string; page: number; limit: number }) =>
      unwrap(api.GET(base, { params: { path: { projectId }, query } })),
    /** Without a `view`, for the audience and in the language of the draft. */
    readReport: (id: string, view: { template?: string; language?: ReportLanguage } = {}) =>
      unwrap(api.GET(`${base}/{id}`, { params: { path: pathOf(id), query: view } })),
    prepareReport: (reviewId: string, body: Schemas['AcceptanceReportServicePrepareReportBody']) =>
      unwrap(
        api.POST('/api/v1/projects/{projectId}/acceptance-reviews/{id}/reports', {
          params: { path: pathOf(reviewId) },
          body,
        }),
      ),
    updateReport: (id: string, body: Schemas['AcceptanceReportServiceUpdateReportBody']) =>
      unwrap(api.PATCH(`${base}/{id}`, { params: { path: pathOf(id) }, body })),
  }
}
