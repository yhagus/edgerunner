import { describe, expect, it } from 'vitest'
import { reportPassRate } from '../../app/utils/test-run-report'

describe('Test Run Report pass rate', () => {
  it('uses full outcome counts and excludes skipped tests', () => {
    expect(reportPassRate({ passed: 85, failed: 5, flaky: 5 })).toBe('89.47%')
    expect(reportPassRate({ passed: 80, failed: 20, flaky: 0 })).toBe('80.00%')
  })

  it('has no rate without completed non-skipped tests', () => {
    expect(reportPassRate({ passed: 0, failed: 0, flaky: 0 })).toBe('N/A')
  })
})
