import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

export interface TestRunFilter {
  status?: string
  mode?: string
  targetEnvironmentId?: string
  chatThreadId?: string
  runPresetId?: string
  scheduledRunId?: string
}

interface Page {
  page: number
  limit: number
}

/** Reads, launches and cancels the Test Runs of the open Project. */
export function useTestRuns() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/test-runs'

  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listRuns: (query: TestRunFilter & Page) =>
      unwrap(api.GET(base, { params: { path: { projectId }, query } })),
    readRun: (id: string) => unwrap(api.GET(`${base}/{id}`, { params: { path: pathOf(id) } })),
    launchRun: (body: Schemas['TestRunServiceCreateTestRunBody']) =>
      unwrap(api.POST(base, { params: { path: { projectId } }, body })),
    cancelRun: (id: string) =>
      unwrap(api.POST(`${base}/{id}/cancel`, { params: { path: pathOf(id) }, body: {} })),
    listResults: (id: string, query: { status?: string } & Page) =>
      unwrap(api.GET(`${base}/{id}/results`, { params: { path: pathOf(id), query } })),
    listArtifacts: (id: string) =>
      unwrap(api.GET(`${base}/{id}/artifacts`, { params: { path: pathOf(id) } })),
    createEventLink: (id: string) =>
      unwrap(api.POST(`${base}/{id}/event-links`, { params: { path: pathOf(id) }, body: {} })),
    createPreviewLink: (id: string) =>
      unwrap(api.POST(`${base}/{id}/preview-links`, { params: { path: pathOf(id) }, body: {} })),
  }
}
