import type { Schemas } from '~/api/api-client'

export type Verification = Schemas['Verification']
export type RequirementVerification = Schemas['RequirementVerification']
export type CriterionVerification = Schemas['CriterionVerification']
export type VerificationAttempt = Schemas['VerificationAttempt']
export type PriorEvidence = Schemas['PriorEvidence']
export type DeliveryUpdate = Schemas['DeliveryUpdate']
export type Reverification = Schemas['Reverification']
export type EvidenceReference = Schemas['EvidenceReference']

/** The API's limits, see api/project/v1/verification.proto. */
export const verificationLimits = {
  person: 200,
  note: 2_000,
  observation: 10_000,
  reason: 2_000,
  businessImpact: 2_000,
  rejectionReason: 2_000,
  referencesPerKind: 20,
} as const

export const deliveryStatuses = {
  awaiting_delivery: { label: 'Awaiting delivery', color: 'neutral' },
  partially_delivered: { label: 'Partially delivered', color: 'warning' },
  delivered: { label: 'Delivered', color: 'success' },
} as const

export const attemptResults = {
  met: { label: 'Met', color: 'success' },
  failed: { label: 'Failed', color: 'error' },
  blocked: { label: 'Blocked', color: 'warning' },
  incomplete: { label: 'Incomplete', color: 'neutral' },
} as const

export const criterionStates = {
  met: { label: 'Met', color: 'success' },
  failed: { label: 'Failed', color: 'error' },
  reverification_required: {
    label: 'Reverification required',
    color: 'warning',
  },
  blocked: { label: 'Blocked', color: 'warning' },
  in_review: { label: 'In review', color: 'info' },
  awaiting_verification: { label: 'Awaiting verification', color: 'neutral' },
} as const

export const requirementOutcomes = {
  changes_required: { label: 'Changes required', color: 'error' },
  reverification_required: {
    label: 'Reverification required',
    color: 'warning',
  },
  meets_expectations: { label: 'Meets expectations', color: 'success' },
  unable_to_verify: { label: 'Unable to verify', color: 'warning' },
  in_review: { label: 'In review', color: 'info' },
  awaiting_verification: { label: 'Awaiting verification', color: 'neutral' },
} as const

export type DeliveryStatus = keyof typeof deliveryStatuses
export type AttemptResult = keyof typeof attemptResults

/** An attempt of this review, and what it still counts for. */
export interface HistoryAttempt extends VerificationAttempt {
  /** A confirmed correction replaces it. */
  isCorrected: boolean
  /** It checked a wording that a Scope Change has revised since. */
  isEarlierWording: boolean
  /** It gives the criterion its state. */
  isCurrent: boolean
  canConfirm: boolean
  canReject: boolean
}

export interface CitedEvidence {
  testRunIds: string[]
  artifactIds: string[]
  findingIds: string[]
}

export interface HistoryEvidence extends PriorEvidence {
  canReconfirm: boolean
}

export interface CriterionHistory {
  /** Oldest first. */
  attempts: HistoryAttempt[]
  prior: HistoryEvidence[]
  /** Withdrawals of the evidence on the current wording, oldest first. */
  reverifications: Reverification[]
}

/** What has been checked of one criterion in scope, here and before. */
export function criterionHistory(
  { attempts, priorEvidence, reverifications }: Verification,
  requirementId: string,
  criterion: CriterionVerification,
): CriterionHistory {
  const isOfCriterion = (attempt: VerificationAttempt) =>
    attempt.requirementId === requirementId && attempt.criterionId === criterion.criterionId
  const own = attempts.filter(isOfCriterion)
  const ownIds = new Set(own.map(({ id }) => id))
  const corrected = new Set(
    own
      .filter(({ confirmation }) => confirmation)
      .map(({ correctsAttemptId }) => correctsAttemptId),
  )
  const withdrawn = reverifications.filter(
    (reverification) =>
      reverification.requirementId === requirementId &&
      reverification.criterionId === criterion.criterionId &&
      reverification.wordingRevision === criterion.wordingRevision,
  )
  const lastWithdrawal = withdrawn.at(-1)
  /** A check from before a Reverification is not the fresh one it asks for. */
  const isWithdrawn = ({ recordedAt }: VerificationAttempt) =>
    lastWithdrawal !== undefined && Date.parse(recordedAt) <= Date.parse(lastWithdrawal.recordedAt)
  const reconfirmed = new Set(
    own
      .filter(({ wordingRevision }) => wordingRevision === criterion.wordingRevision)
      .filter((attempt) => !isWithdrawn(attempt))
      .map(({ sourceAttemptId }) => sourceAttemptId),
  )

  return {
    attempts: own.map((attempt) => {
      const isEarlierWording = attempt.wordingRevision !== criterion.wordingRevision
      return {
        ...attempt,
        isEarlierWording,
        isCorrected: corrected.has(attempt.id),
        isCurrent: attempt.id === criterion.currentAttemptId,
        // A stale result can only be rejected.
        canConfirm: attempt.state === 'proposed' && attempt.result !== 'incomplete',
        canReject: attempt.state === 'proposed' || attempt.state === 'stale',
      }
    }),
    prior: priorEvidence
      .filter(({ attempt }) => isOfCriterion(attempt))
      // What cannot be reused and was checked here is in the history already.
      .filter(({ attempt, reusable }) => reusable || !ownIds.has(attempt.id))
      .map((evidence) => ({
        ...evidence,
        canReconfirm: evidence.reusable && !reconfirmed.has(evidence.attempt.id),
      })),
    reverifications: withdrawn,
  }
}

/** The checks of requirements and criteria that are not in scope any more. */
export function attemptsOutsideScope({ attempts, requirements }: Verification) {
  const inScope = new Set(
    requirements.flatMap(({ requirementId, criteria }) =>
      criteria.map(({ criterionId }) => `${requirementId}/${criterionId}`),
    ),
  )
  return attempts.filter(
    ({ requirementId, criterionId }) => !inScope.has(`${requirementId}/${criterionId}`),
  )
}

export const verificationErrorMessages = {
  VERIFICATION_OUTDATED:
    'The Agreed Scope changed in the meantime. Check the current wording, then try again.',
  VERIFICATION_CONFIRMED: 'This result is already confirmed.',
  VERIFICATION_REJECTED: 'This result is already rejected.',
  ACCEPTANCE_REVIEW_NOT_CONFIRMED: 'Confirm the Agreed Scope before recording evidence.',
}

/** How an attempt stands with QA, by VerificationAttempt.state. */
export function attemptStateLabel({ state }: Pick<VerificationAttempt, 'state'>): string {
  if (state === 'confirmed') return 'Confirmed'
  if (state === 'rejected') return 'Rejected'
  if (state === 'stale') return 'Stale'
  return 'Not confirmed'
}

const evidenceKinds: Record<string, string> = {
  test_run: 'Test Run',
  test_artifact: 'Test Artifact',
  qa_finding: 'QA Finding',
}

export function evidenceKindLabel(kind: string): string {
  return evidenceKinds[kind] ?? kind
}

export function deliveryStatusLabel(status: string): string {
  return isDeliveryStatus(status) ? deliveryStatuses[status].label : status
}

function isDeliveryStatus(status: string): status is DeliveryStatus {
  return status in deliveryStatuses
}
