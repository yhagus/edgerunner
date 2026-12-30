import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Prepares, edits and issues the reports of the open Project. */
export function useAcceptanceReports() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/acceptance-reports'
  const editions = '/api/v1/projects/{projectId}/acceptance-report-editions'
  const pathOf = (id: string) => ({ projectId, id })
  const mediaPathOf = (id: string, mediaId: string) => ({ projectId, id, mediaId })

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
    previewReport: (id: string) =>
      unwrap(api.GET(`${base}/{id}/preview`, { params: { path: pathOf(id) } })),
    readDraftMedia: (id: string, mediaId: string) =>
      unwrap(
        api.GET(`${base}/{id}/media/{mediaId}`, { params: { path: mediaPathOf(id, mediaId) } }),
      ),
    issueEdition: (id: string, body: Schemas['AcceptanceReportServiceIssueReportEditionBody']) =>
      unwrap(api.POST(`${base}/{id}/editions`, { params: { path: pathOf(id) }, body })),
    listEditions: (query: { reviewId?: string; page: number; limit: number }) =>
      unwrap(api.GET(editions, { params: { path: { projectId }, query } })),
    readEdition: (id: string) =>
      unwrap(api.GET(`${editions}/{id}`, { params: { path: pathOf(id) } })),
    readEditionMedia: (id: string, mediaId: string) =>
      unwrap(
        api.GET(`${editions}/{id}/media/{mediaId}`, {
          params: { path: mediaPathOf(id, mediaId) },
        }),
      ),
  }
}
