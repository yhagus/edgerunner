import { commentaryFields, omittedText, reportTemplates, reportTypes } from './acceptance-report'
import type { ReportTemplate, ReportType } from './acceptance-report'
import { businessPriorities } from './business-requirement'
import type { BusinessPriority } from './business-requirement'
import { decisionOutcomes, overallStatuses, responsibilities } from './decision'
import type { Responsibility } from './decision'
import { measureText, progressMeasures, readinessReasonCodes, readinessStatuses } from './progress'
import type { ProgressMeasure } from './progress'
import { indonesianReportWords } from './report-language-id'
import { englishMovement, measureMovementText, scopeGrowthText } from './trend'
import type { MovementWords } from './trend'
import { attemptResults, criterionStates, requirementOutcomes } from './verification'

/** The languages a report can be read in, whatever that of the dashboard. */
export const reportLanguages = {
  en: { label: 'English' },
  id: { label: 'Bahasa Indonesia' },
} as const

export type ReportLanguage = keyof typeof reportLanguages

export function isReportLanguage(value: string): value is ReportLanguage {
  return value in reportLanguages
}

export function reportLanguageLabel(language: string): string {
  return isReportLanguage(language) ? reportLanguages[language].label : language
}

export interface Badge {
  label: string
  color: 'success' | 'error' | 'warning' | 'info' | 'neutral'
}

export type Measure = (typeof progressMeasures)[number]['key']

/** Everything a report says in its own words, in one language. */
export interface ReportWords {
  locale: string
  types: Record<ReportType, string>
  templates: Record<ReportTemplate, string>
  commentary: Record<(typeof commentaryFields)[number]['key'], string>
  measures: Record<Measure, string>
  priorities: Record<BusinessPriority, string>
  responsibilities: Record<Responsibility, string>
  badges: {
    readiness: Record<keyof typeof readinessStatuses, Badge>
    reasons: Record<keyof typeof readinessReasonCodes, Badge>
    decisions: Record<keyof typeof overallStatuses, Badge>
    outcomes: Record<keyof typeof requirementOutcomes, Badge>
    criteria: Record<keyof typeof criterionStates, Badge>
    results: Record<keyof typeof attemptResults, Badge>
  }
  /** By reason code. A code without one keeps what the API says. */
  nextActions: Partial<Record<keyof typeof readinessReasonCodes, string>>
  movement: MovementWords
  measureText: (measure: ProgressMeasure, total: number) => string
  measureMovement: typeof measureMovementText
  scopeGrowth: (startTotal: number, endTotal: number) => string
  /** What the template leaves out, by the names of `omittedSections`. */
  omitted: (sections: string[]) => string | undefined
  text: {
    version: string
    phase: string
    deliveryOrder: string
    mainSequence: string
    agreedScopeRevision: string
    asRecordedOn: string
    files: string
    scopeAndProgress: string
    comparedWithFirst: string
    changesTitle: string
    noEarlierReport: string
    since: string
    readinessTitle: string
    essentialAtRisk: string
    essentialAtRiskDetail: string
    everythingMet: string
    reasonsList: string
    next: string
    problemsTitle: string
    noProblems: string
    recommendationTitle: string
    noRecommendation: string
    outdatedRecommendation: string
    decisionTitle: string
    historicalFrom: string
    historicalTo: string
    noDecision: string
    wholeReview: string
    decidedOn: string
    commitmentsTitle: string
    noCommitments: string
    owner: string
    due: string
    overdue: string
    currentReadinessTitle: string
    byLatestDelivery: string
    approvedChanges: string
    byArea: string
    area: string
    byPriority: string
    priority: string
    currentScope: string
    excluded: string
    originalScope: string
    optional: string
    evidenceTitle: string
    noEvidence: string
    observedOn: string
    stabilityTitle: string
    outstanding: string
    restored: string
    recurring: string
    affectedEssential: string
    superseded: string
    decisionSuperseded: string
    conflicts: string
  }
}

function byKey<Key extends string>(pairs: (readonly [Key, string])[]): Record<Key, string> {
  // `Object.fromEntries` widens the keys to any string.
  return Object.fromEntries(pairs) as Record<Key, string>
}

function labelsOf<Key extends string>(entries: Record<Key, { label: string }>) {
  const keys = Object.keys(entries) as Key[]
  return byKey(keys.map((key) => [key, entries[key].label] as const))
}

/** The English of a report is that of the dashboard. */
const englishReportWords: ReportWords = {
  locale: 'en-GB',
  types: labelsOf(reportTypes),
  templates: labelsOf(reportTemplates),
  commentary: byKey(commentaryFields.map(({ key, label }) => [key, label] as const)),
  measures: byKey(progressMeasures.map(({ key, label }) => [key, label] as const)),
  priorities: labelsOf(businessPriorities),
  responsibilities,
  badges: {
    readiness: readinessStatuses,
    reasons: readinessReasonCodes,
    decisions: { ...overallStatuses, ...decisionOutcomes },
    outcomes: requirementOutcomes,
    criteria: criterionStates,
    results: attemptResults,
  },
  nextActions: {},
  movement: englishMovement,
  measureText,
  measureMovement: measureMovementText,
  scopeGrowth: scopeGrowthText,
  omitted: omittedText,
  text: {
    version: 'version',
    phase: 'phase',
    deliveryOrder: 'Delivery Order',
    mainSequence: 'Main',
    agreedScopeRevision: 'Agreed Scope revision',
    asRecordedOn: 'as recorded on',
    files: 'Screenshots and recordings',
    scopeAndProgress: 'Scope and progress',
    comparedWithFirst: 'Compared with what was first agreed.',
    changesTitle: 'Changes since the previous report',
    noEarlierReport: 'There is no earlier report to compare with, so no change is shown.',
    since: 'Since',
    readinessTitle: 'Business Readiness',
    essentialAtRisk: 'An Essential capability is broken or needs checking',
    essentialAtRiskDetail: 'The overall percentages do not show this launch risk.',
    everythingMet: 'Every agreed requirement is met.',
    reasonsList: 'Reasons and next actions',
    next: 'Next',
    problemsTitle: 'Outstanding problems',
    noProblems: 'No Regression is outstanding.',
    recommendationTitle: 'QA recommendation',
    noRecommendation: 'QA has not recorded a recommendation.',
    outdatedRecommendation: 'Made for an earlier state of the records.',
    decisionTitle: 'Acceptance decision',
    historicalFrom: 'Historical: the delivery was completed on',
    historicalTo: 'This is what was decided then, not what works now.',
    noDecision: 'No Acceptance Decision has been assigned or recorded.',
    wholeReview: 'Whole review',
    decidedOn: 'on',
    commitmentsTitle: 'Open commitments',
    noCommitments: 'No commitments are outstanding.',
    owner: 'Owner',
    due: 'due',
    overdue: 'overdue',
    currentReadinessTitle: 'Current readiness of these requirements',
    byLatestDelivery: 'By their latest delivery',
    approvedChanges: 'Approved Scope Changes',
    byArea: 'By Business Area',
    area: 'Business Area',
    byPriority: 'By priority',
    priority: 'Priority',
    currentScope: 'Current scope',
    excluded: 'Excluded',
    originalScope: 'Original scope',
    optional: 'optional',
    evidenceTitle: 'Selected evidence',
    noEvidence: 'No evidence was selected.',
    observedOn: 'on',
    stabilityTitle: 'Regressions and failures',
    outstanding: 'Outstanding',
    restored: 'Restored',
    recurring: 'Recurring',
    affectedEssential: 'Affected Essential',
    superseded: 'Superseded by',
    decisionSuperseded: 'decision superseded',
    conflicts:
      'Parallel deliveries of one Delivery Order disagree about these requirements, so there are no combined figures.',
  },
}

/** A language this dashboard does not know reads as English. */
export function reportWords(language: string): ReportWords {
  return language === 'id' ? indonesianReportWords : englishReportWords
}

/** A value the API may have that the words do not know is shown as it is. */
export function wordFor(words: Partial<Record<string, string>>, value: string): string {
  return words[value] ?? value
}

export function badgeLabel(badges: Partial<Record<string, Badge>>, value: string): string {
  return badges[value]?.label ?? value
}
