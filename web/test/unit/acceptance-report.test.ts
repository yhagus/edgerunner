import { describe, expect, it } from 'vitest'
import {
  earlierReports,
  newReportLink,
  omittedText,
  prepareReportBody,
  withSuggestion,
} from '../../app/utils/acceptance-report'

const empty = {
  type: 'progress' as const,
  language: 'en' as const,
  template: '',
  date: '',
  sinceReportId: '',
  title: '',
}
const now = new Date('2026-03-10T09:00:00Z')

describe('preparing a report', () => {
  it('leaves what was not chosen to the server', () => {
    expect(prepareReportBody({ ...empty, title: '  ' }, now)).toEqual({
      type: 'progress',
      language: 'en',
    })
  })

  it('takes the figures at the end of an earlier day', () => {
    const body = prepareReportBody({ ...empty, date: '2026-03-05', sinceReportId: 'r1' }, now)

    expect(body).toEqual({
      type: 'progress',
      language: 'en',
      at: '2026-03-05T23:59:59.999999Z',
      sinceReportId: 'r1',
    })
  })

  it('offers to count changes only from reports before the effective date', () => {
    const reports = [
      { id: 'late', effectiveAt: '2026-03-06T00:00:00Z' },
      { id: 'early', effectiveAt: '2026-03-01T10:00:00Z' },
    ]

    expect(earlierReports(reports, '2026-03-05', now).map(({ id }) => id)).toEqual(['early'])
    expect(earlierReports(reports, '', now)).toHaveLength(2)
  })

  it('links to the form for a review and a type', () => {
    expect(newReportLink('p', { reviewId: 'r', type: 'acceptance' })).toBe(
      '/projects/p/user-acceptance/reports/new?reviewId=r&type=acceptance',
    )
  })
})

describe('the report as an audience reads it', () => {
  it('says what detail was filtered out and that the figures are complete', () => {
    expect(omittedText(['criteria'])).toBe(
      'Filtered for this audience: acceptance criteria are left out. The figures count everything.',
    )
    expect(omittedText(['original_scope', 'requirements', 'evidence'])).toBe(
      'Filtered for this audience: the original scope, requirements and selected evidence are left out. The figures count everything.',
    )
  })

  it('says nothing when nothing was filtered', () => {
    expect(omittedText([])).toBeUndefined()
  })
})

describe('a suggested explanation', () => {
  it('fills an empty text', () => {
    expect(withSuggestion('', 'Refunds are late.')).toBe('Refunds are late.')
  })

  it('is added below what QA already wrote', () => {
    expect(withSuggestion('Mine.', 'Theirs.')).toBe('Mine.\n\nTheirs.')
  })
})
