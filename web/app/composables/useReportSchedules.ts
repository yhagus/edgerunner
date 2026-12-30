import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'

/** Reads and changes the Report Schedules of the open Project. */
export function useReportSchedules() {
  const api = useApi()
  const projectId = useProject().value.id
  const base = '/api/v1/projects/{projectId}/report-schedules'
  const pathOf = (id: string) => ({ projectId, id })

  return {
    projectId,
    listSchedules: () => unwrap(api.GET(base, { params: { path: { projectId } } })),
    createSchedule: (body: Schemas['ReportScheduleServiceCreateReportScheduleBody']) =>
      unwrap(api.POST(base, { params: { path: { projectId } }, body })),
    /** Its drafts are for the current user afterwards, unless this only disables it. */
    updateSchedule: (id: string, body: Schemas['ReportScheduleServiceUpdateReportScheduleBody']) =>
      unwrap(api.PATCH(`${base}/{id}`, { params: { path: pathOf(id) }, body })),
    deleteSchedule: (id: string) => api.DELETE(`${base}/{id}`, { params: { path: pathOf(id) } }),
  }
}
