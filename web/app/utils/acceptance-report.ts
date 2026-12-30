import type { Schemas } from '~/api/api-client'
import type { ReportLanguage } from './report-language'
import { translateReportRequest } from './report-translation'
import { dayEndInstant } from './trend'
import { attemptResults, criterionStates } from './verification'

export type AcceptanceReport = Schemas['AcceptanceReport']
export type ReportContent = Schemas['ReportContent']
export type ReportCommentary = Schemas['ReportCommentary']

/** What a report shows to an audience, without what only its editor sees. */
export type ReportDocumentData = Pick<
  AcceptanceReport,
  | 'type'
  | 'template'
  | 'language'
  | 'localizedTitle'
  | 'localizedCommentary'
  | 'content'
  | 'omittedSections'
>

export const reportTypes = {
  progress: { label: 'Progress Report' },
  acceptance: { label: 'Acceptance Report' },
} as const

export type ReportType = keyof typeof reportTypes

export const reportTemplates = {
  executive_summary: { label: 'Executive Summary' },
  business_acceptance: { label: 'Business Acceptance' },
  detailed_verification: { label: 'Detailed Verification' },
} as const

export type ReportTemplate = keyof typeof reportTemplates

export const reportTemplateItems = Object.entries(reportTemplates).map(([value, { label }]) => ({
  value,
  label,
}))

/** The texts QA writes, in the order a report reads them. */
export const commentaryFields = [
  { key: 'summary', label: 'Summary' },
  { key: 'businessImpact', label: 'Business impact' },
  { key: 'risks', label: 'Risks' },
  { key: 'nextActions', label: 'Next actions' },
] as const

/** The API's limits, see api/project/v1/acceptance_report.proto. */
export const reportLimits = { title: 250, commentary: 4000, evidence: 100, reason: 1000 } as const

export const reportErrorMessages = {
  ACCEPTANCE_REVIEW_NOT_CONFIRMED: 'Confirm the Agreed Scope of the review first.',
  ACCEPTANCE_REPORT_CHANGED:
    'Somebody else changed this draft. Copy your text, then reload the page.',
  ACCEPTANCE_REPORT_ISSUED: 'The latest revision already has this content.',
}

export function isReportType(value: string): value is ReportType {
  return value in reportTypes
}

export function isReportTemplate(value: string): value is ReportTemplate {
  return value in reportTemplates
}

export function reportTypeLabel(type: string): string {
  return isReportType(type) ? reportTypes[type].label : type
}

export function reportTemplateLabel(template: string): string {
  return isReportTemplate(template) ? reportTemplates[template].label : template
}

export function attemptResultLabel(result: string): string {
  return labelOf(attemptResults, result)
}

export function criterionStateLabel(state: string): string {
  return labelOf(criterionStates, state)
}

/** A value the API may have that this dashboard does not know is shown as it is. */
function labelOf(labels: Record<string, { label: string }>, value: string): string {
  return labels[value]?.label ?? value
}

export function reportsLink(projectId: string): string {
  return `/projects/${projectId}/user-acceptance/reports`
}

export function reportLink(projectId: string, reportId: string): string {
  return `${reportsLink(projectId)}/${reportId}`
}

export function editionsLink(projectId: string, reviewId?: string): string {
  const query = reviewId ? `?${new URLSearchParams({ reviewId }).toString()}` : ''
  return `${reportsLink(projectId)}/editions${query}`
}

export function editionLink(projectId: string, editionId: string): string {
  return `${reportsLink(projectId)}/editions/${editionId}`
}

export function newReportLink(
  projectId: string,
  { reviewId, type }: { reviewId?: string; type: ReportType },
): string {
  const query = new URLSearchParams({ ...(reviewId ? { reviewId } : {}), type })
  return `${reportsLink(projectId)}/new?${query.toString()}`
}

export interface PrepareReportInput {
  type: ReportType
  language: ReportLanguage
  /** Empty for the usual one of the type. */
  template: string
  /** A date as `YYYY-MM-DD`; empty for now. */
  date: string
  sinceReportId: string
  title: string
}

export function prepareReportBody(
  { type, language, template, date, sinceReportId, title }: PrepareReportInput,
  now = new Date(),
): Schemas['AcceptanceReportServicePrepareReportBody'] {
  const at = dayEndInstant(date, now)
  return {
    type,
    language,
    ...(template ? { template } : {}),
    ...(at ? { at } : {}),
    ...(sinceReportId ? { sinceReportId } : {}),
    ...(title.trim() ? { title: title.trim() } : {}),
  }
}

/** The reports that changes can be counted from for figures of `date`. */
export function earlierReports<Report extends { effectiveAt: string }>(
  reports: Report[],
  date: string,
  now = new Date(),
): Report[] {
  const at = dayEndInstant(date, now)
  const limit = at ? Date.parse(at) : now.getTime()
  return reports.filter(({ effectiveAt }) => Date.parse(effectiveAt) < limit)
}

const omittedNames: Record<string, string> = {
  original_scope: 'the original scope',
  requirements: 'requirements',
  criteria: 'acceptance criteria',
  areas: 'Business Areas',
  evidence: 'selected evidence',
}

export function omittedText(sections: string[]): string | undefined {
  if (sections.length === 0) return undefined
  const names = sections.map((section) => omittedNames[section] ?? section)
  const list = new Intl.ListFormat('en-GB').format(names)
  return `Filtered for this audience: ${list} are left out. The figures count everything.`
}

export function withSuggestion(current: string, suggestion: string): string {
  return current.trim() ? `${current}\n\n${suggestion}` : suggestion
}

/** What the agent is asked after a draft was prepared from a chat. */
export function explainReportRequest({ id, language }: { id: string; language: string }): string {
  const explain = `Read report draft ${id} with get_acceptance_report and suggest explanations of its recorded figures with suggest_report_explanations.`
  return language === 'id' ? `${explain} ${translateReportRequest(id, language)}` : explain
}
