import type { Schemas } from '~/api/api-client'
import { testRunMode } from './test-run'

export type QaFinding = Schemas['QaFindingView']
export type QaFindingSummary = Schemas['QaFindingSummary']
export type QaFindingTestRun = Schemas['QaFindingTestRun']
export type QaFindingArtifact = Schemas['QaFindingArtifact']
export type QaFindingCodeReference = Schemas['QaFindingCodeReference']

/** The most serious one first. */
export const qaFindingSeverities = {
  critical: { label: 'Critical', color: 'error', icon: 'i-lucide-octagon-alert' },
  high: { label: 'High', color: 'warning', icon: 'i-lucide-chevrons-up' },
  medium: { label: 'Medium', color: 'info', icon: 'i-lucide-equal' },
  low: { label: 'Low', color: 'neutral', icon: 'i-lucide-chevron-down' },
} as const

export type QaFindingSeverity = keyof typeof qaFindingSeverities

export function isQaFindingSeverity(severity: unknown): severity is QaFindingSeverity {
  return typeof severity === 'string' && severity in qaFindingSeverities
}

export const qaFindingStatuses = {
  draft: { label: 'Draft', color: 'neutral', icon: 'i-lucide-pencil-line' },
  open: { label: 'Open', color: 'info', icon: 'i-lucide-circle-dot' },
  in_progress: { label: 'In progress', color: 'warning', icon: 'i-lucide-hammer' },
  resolved: { label: 'Resolved', color: 'success', icon: 'i-lucide-check' },
  dismissed: { label: 'Dismissed', color: 'neutral', icon: 'i-lucide-ban' },
} as const

export type QaFindingStatus = keyof typeof qaFindingStatuses

export function isQaFindingStatus(status: unknown): status is QaFindingStatus {
  return typeof status === 'string' && status in qaFindingStatuses
}

/** Whether the agent wrote a finding that no user has reviewed yet. */
export function isAgentDraft({ origin, status }: Pick<QaFinding, 'origin' | 'status'>): boolean {
  return origin === 'agent' && status === 'draft'
}

/** "src/cart.ts:3-5", or "src/cart.ts:3" for one line. */
export function codeLocation({
  path,
  startLine,
  endLine,
}: Pick<QaFindingCodeReference, 'path' | 'startLine' | 'endLine'>): string {
  return `${path}:${startLine === endLine ? startLine : `${startLine}-${endLine}`}`
}

/** "Lines 3 to 5", or "Line 3". */
export function linesLabel({
  startLine,
  endLine,
}: Pick<QaFindingCodeReference, 'startLine' | 'endLine'>): string {
  return startLine === endLine ? `Line ${startLine}` : `Lines ${startLine} to ${endLine}`
}

/** Names who wrote a finding: a user, or the agent for one. */
export function qaFindingAuthor({
  origin,
  createdBy,
}: Pick<QaFinding, 'origin' | 'createdBy'>): string {
  return origin === 'agent' ? `by the agent for ${createdBy.name}` : `by ${createdBy.name}`
}

/** Names a linked Test Run, also one that is gone: "Browser, Dec 24, 2026, 10:10 PM". */
export function qaFindingTestRunLabel({
  mode,
  createdAt,
}: Pick<QaFindingTestRun, 'mode' | 'createdAt'>): string {
  const time = new Date(createdAt).toLocaleString('en', { dateStyle: 'medium', timeStyle: 'short' })
  return `${testRunMode(mode).label}, ${time}`
}
