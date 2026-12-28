import type { TestRunCounts } from './test-run'

/** Calculates the rate over finished, non-skipped tests, counting flaky tests once. */
export function reportPassRate(counts: Pick<TestRunCounts, 'passed' | 'failed' | 'flaky'>): string {
  const denominator = counts.passed + counts.failed + counts.flaky
  return denominator ? `${((counts.passed / denominator) * 100).toFixed(2)}%` : 'N/A'
}
