import type { Schemas } from '~/api/api-client'
import { reportsLink } from './acceptance-report'

export type ReportSchedule = Schemas['ReportSchedule']

/** Wording for the codes that Report Schedules can answer with. */
export const reportScheduleErrors = {
  REPORT_SCHEDULE_EXISTS:
    'This review already has a schedule for that audience. Edit that one instead.',
  ACCEPTANCE_REVIEW_NOT_CONFIRMED: 'Confirm the Agreed Scope of the review first.',
}

/** Reporting periods to start from. */
export const commonReportSchedules = [
  { label: 'Every day', cron: '0 6 * * *' },
  { label: 'Every Monday', cron: '0 6 * * 1' },
  { label: 'Every Friday', cron: '0 15 * * 5' },
  { label: 'Every month', cron: '0 6 1 * *' },
]

export function reportSchedulesLink(projectId: string): string {
  return `${reportsLink(projectId)}/schedules`
}
