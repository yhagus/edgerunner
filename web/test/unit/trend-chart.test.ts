import { describe, expect, it } from 'vitest'
import { trendChart } from '../../app/utils/trend-chart'

const size = { width: 100, height: 100 }

function point(at: string, percent: number | null) {
  const measure = { count: percent === null ? 0 : 1, percent }
  const total = percent === null ? 0 : 2
  return {
    at,
    agreementRevision: 1,
    measures: { total, delivered: measure, verified: measure, met: measure },
  }
}

describe('trend chart', () => {
  it('holds a value until the next change and starts where something was agreed', () => {
    const chart = trendChart({
      key: 'met',
      size,
      checkpoints: [],
      points: [
        point('2026-01-01T00:00:00Z', null),
        point('2026-01-02T00:00:00Z', 100),
        point('2026-01-03T00:00:00Z', 50),
      ],
    })

    expect(chart.path).toBe('M50 0 H100 V50')
    expect(chart.actual.map(({ percent }) => percent)).toEqual([100, 50])
  })

  it('marks a later checkpoint without drawing the actual line towards it', () => {
    const chart = trendChart({
      key: 'met',
      size,
      checkpoints: [{ planned: { date: '2026-01-02', delivered: 0, verified: 0, met: 80 } }],
      points: [point('2026-01-01T00:00:00Z', 0), point('2026-01-01T00:00:00Z', 0)],
    })

    expect(chart.planned).toMatchObject([{ x: 100, y: 20, percent: 80, date: '2026-01-02' }])
    expect(chart.path).toBe('M0 100 H0 V100')
  })
})
