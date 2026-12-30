import { describe, expect, it } from 'vitest'
import { attemptsOutsideScope, criterionHistory } from '~/utils/verification'
import type { Verification, VerificationAttempt } from '~/utils/verification'

const sam = { id: 'u1', name: 'Sam Lee' }
const confirmation = { confirmedBy: sam, confirmedAt: '2026-01-06T10:00:00Z' }

function attempt(over: Partial<VerificationAttempt> & { id: string }): VerificationAttempt {
  return {
    reviewId: 'v1',
    requirementId: 'r1',
    criterionId: 'c1',
    criterionText: 'An invoice is emailed',
    wordingRevision: 2,
    agreementRevision: 2,
    deliveryStatus: 'delivered',
    result: 'met',
    observer: 'Dana',
    observedOn: '2026-01-05',
    observation: 'Seen',
    files: [],
    correctsAttemptId: '',
    sourceAttemptId: '',
    recordedBy: sam,
    recordedAt: '2026-01-05T10:00:00Z',
    confirmation: null,
    businessImpact: '',
    origin: 'manual',
    state: over.confirmation ? 'confirmed' : 'proposed',
    rejection: null,
    references: [],
    ...over,
  }
}

const criterion = {
  criterionId: 'c1',
  text: 'An invoice is emailed',
  mandatory: true,
  wordingRevision: 2,
  state: 'in_review',
  currentAttemptId: '',
  reverificationId: '',
}

function verification(over: Partial<Verification>): Verification {
  return {
    agreementRevision: 2,
    requirements: [
      {
        requirementId: 'r1',
        businessAreaId: 'a1',
        businessAreaName: 'Billing',
        reference: 'FIN-7',
        title: 'Issue invoices',
        priority: 'essential',
        deliveryStatus: 'delivered',
        outcome: 'in_review',
        criteria: [criterion],
      },
    ],
    deliveryUpdates: [],
    attempts: [],
    priorEvidence: [],
    reverifications: [],
    failures: [],
    ...over,
  }
}

const historyOf = (value: Verification) => criterionHistory(value, 'r1', criterion)

describe('criterionHistory', () => {
  it('offers to confirm only a proposed result on the current wording', () => {
    const { attempts } = historyOf(
      verification({
        attempts: [
          attempt({ id: 'proposed' }),
          attempt({ id: 'confirmed', confirmation }),
          attempt({ id: 'incomplete', result: 'incomplete' }),
          attempt({ id: 'earlier', wordingRevision: 1, state: 'stale' }),
          attempt({ id: 'rejected', state: 'rejected' }),
          attempt({ id: 'elsewhere', criterionId: 'c2' }),
        ],
      }),
    )

    expect(attempts.map(({ id, canConfirm }) => [id, canConfirm])).toEqual([
      ['proposed', true],
      ['confirmed', false],
      ['incomplete', false],
      ['earlier', false],
      ['rejected', false],
    ])
  })

  it('offers to reject what is neither confirmed nor rejected yet', () => {
    const { attempts } = historyOf(
      verification({
        attempts: [
          attempt({ id: 'proposed' }),
          attempt({ id: 'incomplete', result: 'incomplete' }),
          attempt({ id: 'stale', wordingRevision: 1, state: 'stale' }),
          attempt({ id: 'confirmed', confirmation }),
          attempt({ id: 'rejected', state: 'rejected' }),
        ],
      }),
    )

    expect(attempts.filter(({ canReject }) => canReject).map(({ id }) => id)).toEqual([
      'proposed',
      'incomplete',
      'stale',
    ])
  })

  it('marks an attempt as corrected once its correction is confirmed', () => {
    const wrong = attempt({ id: 'wrong', result: 'failed', confirmation })
    const fix = attempt({ id: 'fix', correctsAttemptId: 'wrong' })

    expect(historyOf(verification({ attempts: [wrong, fix] })).attempts[0]?.isCorrected).toBe(false)
    expect(
      historyOf(verification({ attempts: [wrong, { ...fix, confirmation }] })).attempts[0]
        ?.isCorrected,
    ).toBe(true)
  })

  it('offers reconfirmation of a reusable success until it has been reconfirmed', () => {
    const source = attempt({ id: 'old', reviewId: 'v0', confirmation })
    const priorEvidence = [{ attempt: source, reviewName: 'Spring', reusable: true }]

    expect(historyOf(verification({ priorEvidence })).prior[0]?.canReconfirm).toBe(true)
    const attempts = [attempt({ id: 'again', sourceAttemptId: 'old', confirmation })]
    expect(historyOf(verification({ priorEvidence, attempts })).prior[0]?.canReconfirm).toBe(false)
  })

  it('leaves evidence of an earlier wording that cannot be reused to the history', () => {
    const earlier = attempt({
      id: 'earlier',
      wordingRevision: 1,
      confirmation,
    })
    const priorEvidence = [{ attempt: earlier, reviewName: 'This one', reusable: false }]

    expect(historyOf(verification({ attempts: [earlier], priorEvidence })).prior).toEqual([])
  })
})

describe('criterionHistory after a Reverification', () => {
  const reverification = {
    id: 'rv1',
    reviewId: 'v1',
    requirementId: 'r1',
    criterionId: 'c1',
    criterionText: 'An invoice is emailed',
    wordingRevision: 2,
    agreementRevision: 2,
    reason: 'The mail server was replaced',
    recordedBy: sam,
    recordedAt: '2026-01-07T10:00:00Z',
  }
  const reverifications = [reverification]

  it('offers to confirm only the checks recorded afterwards', () => {
    const attempts = [
      attempt({ id: 'before', state: 'stale' }),
      attempt({ id: 'after', recordedAt: '2026-01-08T10:00:00Z' }),
    ]

    const history = historyOf(verification({ attempts, reverifications }))

    expect(history.attempts.map(({ id, canConfirm }) => [id, canConfirm])).toEqual([
      ['before', false],
      ['after', true],
    ])
    expect(history.reverifications).toEqual(reverifications)
  })

  it('offers to reconfirm prior evidence again', () => {
    const source = attempt({ id: 'old', reviewId: 'v0', confirmation })
    const priorEvidence = [{ attempt: source, reviewName: 'Spring', reusable: true }]
    const attempts = [attempt({ id: 'again', sourceAttemptId: 'old', confirmation })]

    const history = historyOf(verification({ priorEvidence, attempts, reverifications }))

    expect(history.prior[0]?.canReconfirm).toBe(true)
  })
})

describe('attemptsOutsideScope', () => {
  it('keeps the checks of criteria that left the scope', () => {
    const attempts = [
      attempt({ id: 'kept' }),
      attempt({ id: 'removed-criterion', criterionId: 'c2' }),
      attempt({ id: 'removed-requirement', requirementId: 'r2' }),
    ]

    expect(attemptsOutsideScope(verification({ attempts })).map(({ id }) => id)).toEqual([
      'removed-criterion',
      'removed-requirement',
    ])
  })
})
