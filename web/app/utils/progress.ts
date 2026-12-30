import type { Schemas } from '~/api/api-client'
import { businessPriorities, isBusinessPriority } from './business-requirement'
import { attemptResults, deliveryStatusLabel, requirementOutcomes } from './verification'

export type Progress = Schemas['Progress']
export type ProgressMeasures = Schemas['ProgressMeasures']
export type ProgressMeasure = Schemas['ProgressMeasure']
export type Measurement = Schemas['Measurement']
export type MeasurementCause = Schemas['MeasurementCause']
export type MeasureChange = Schemas['MeasureChange']
export type ReadinessReason = Schemas['ReadinessReason']
export type ReadinessRecommendation = Schemas['ReadinessRecommendation']

/** The three measures in the order shown. */
export const progressMeasures = [
  { key: 'delivered', label: 'Delivery Progress' },
  { key: 'verified', label: 'Verification Progress' },
  { key: 'met', label: 'Requirements Met' },
] as const

export const readinessStatuses = {
  ready: { label: 'Ready', color: 'success' },
  ready_with_conditions: { label: 'Ready with conditions', color: 'warning' },
  not_ready: { label: 'Not ready', color: 'error' },
  insufficient_evidence: { label: 'Insufficient evidence', color: 'neutral' },
} as const

export const readinessReasonCodes = {
  ...requirementOutcomes,
  no_mandatory_criterion: { label: 'No mandatory criterion', color: 'warning' },
  no_agreed_scope: { label: 'No Agreed Scope', color: 'neutral' },
} as const

export function measureText({ count, percent }: ProgressMeasure, total: number): string {
  return percent === null ? 'None agreed' : `${count} of ${total} (${percent}%)`
}

/** The Business Areas as rows of `ProgressBreakdown`. */
export function areaRows(areas: Schemas['AreaProgress'][]) {
  return areas.map(({ businessAreaId, businessAreaName, measures }) => ({
    key: businessAreaId,
    name: businessAreaName,
    measures,
  }))
}

/** The priorities as rows of `ProgressBreakdown`. */
export function priorityRows(priorities: Schemas['PriorityProgress'][]) {
  return priorities.map(({ priority, measures }) => ({
    key: priority,
    name: isBusinessPriority(priority) ? businessPriorities[priority].label : priority,
    measures,
  }))
}

export function causeText({ kind, reference, detail }: MeasurementCause): string {
  switch (kind) {
    case 'agreement_confirmed':
      return 'Agreed Scope confirmed'
    case 'scope_change_approved':
      return 'Scope Change approved'
    case 'delivery_update':
      return `${reference} delivery: ${deliveryStatusLabel(detail)}`
    case 'result_confirmed':
      return `${reference} result confirmed: ${resultLabel(detail)}`
    case 'reverification_required':
      return `${reference} Reverification required: ${detail}`
    default:
      return `${reference} ${kind}`.trim()
  }
}

export function changeText({ reference, measure, added }: MeasureChange): string {
  const name =
    measure === 'scope'
      ? 'the Agreed Scope'
      : (progressMeasures.find(({ key }) => key === measure)?.label ?? measure)
  return `${reference} ${added ? 'entered' : 'left'} ${name}`
}

/** Whether something the business cannot operate without is broken or needs checking. */
export function isEssentialAtRisk(reasons: ReadinessReason[]): boolean {
  return reasons.some(
    ({ priority, code }) =>
      priority === 'essential' &&
      (code === 'changes_required' || code === 'reverification_required'),
  )
}

export function nextActionLines(text: string): string[] {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '')
}

function resultLabel(result: string): string {
  return isAttemptResult(result) ? attemptResults[result].label : result
}

function isAttemptResult(result: string): result is keyof typeof attemptResults {
  return result in attemptResults
}
