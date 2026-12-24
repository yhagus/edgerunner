import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads and changes the Scheduled Runs of the open Project. */
export function useScheduledRuns() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/scheduled-runs'

  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listSchedules: () => unwrap(api.GET(base, { params: { path: { projectId } } })),
    createSchedule: (body: Schemas['ScheduledRunServiceCreateScheduledRunBody']) =>
      unwrap(api.POST(base, { params: { path: { projectId } }, body })),
    /** Its runs act for the current user afterwards, unless this only disables it. */
    updateSchedule: (id: string, body: Schemas['ScheduledRunServiceUpdateScheduledRunBody']) =>
      unwrap(api.PATCH(`${base}/{id}`, { params: { path: pathOf(id) }, body })),
    deleteSchedule: (id: string) => api.DELETE(`${base}/{id}`, { params: { path: pathOf(id) } }),
    replaceWebhook: (id: string, body: Schemas['ScheduledRunServiceSetScheduledRunWebhookBody']) =>
      unwrap(api.PUT(`${base}/{id}/webhook`, { params: { path: pathOf(id) }, body })),
    removeWebhook: (id: string) =>
      unwrap(api.DELETE(`${base}/{id}/webhook`, { params: { path: pathOf(id) } })),
  }
}
