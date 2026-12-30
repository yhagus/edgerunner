import type { Schemas } from '~/api/api-client'
import type { progressMeasures } from './progress'
import { lastInstantOf } from './trend'

export type MeasureKey = (typeof progressMeasures)[number]['key']

interface TrendChartInput {
  key: MeasureKey
  /** Of the plotting area, from 0% at the bottom to 100% at the top. */
  size: { width: number; height: number }
  points: Schemas['TrendPoint'][]
  checkpoints: Pick<Schemas['CheckpointResult'], 'planned'>[]
}

/**
 * Places one measure over time. The actual line holds each value until the next
 * change and ends where the period ends. Planned Checkpoints sit at the end of
 * their date, later ones too.
 */
export function trendChart({ key, size, points, checkpoints }: TrendChartInput) {
  const targets = checkpoints.map(({ planned }) => ({
    date: planned.date,
    percent: planned[key],
    time: Date.parse(lastInstantOf(planned.date)),
  }))
  const times = [...points.map(({ at }) => Date.parse(at)), ...targets.map(({ time }) => time)]
  const first = Math.min(...times)
  const span = Math.max(...times) - first
  const xOf = (time: number) => (span === 0 ? 0 : round(((time - first) / span) * size.width))
  const yOf = (percent: number) => round(size.height - (percent / 100) * size.height)

  const actual = points.flatMap(({ at, measures }) => {
    const { percent, count } = measures[key]
    if (percent === null) return []
    const x = xOf(Date.parse(at))
    return [{ at, count, total: measures.total, percent, x, y: yOf(percent) }]
  })
  const path = actual
    .map(({ x, y }, index) => (index === 0 ? `M${x} ${y}` : `H${x} V${y}`))
    .join(' ')

  return {
    path,
    actual,
    planned: targets.map(({ date, percent, time }) => ({
      date,
      percent,
      x: xOf(time),
      y: yOf(percent),
    })),
  }
}

function round(value: number): number {
  return Math.round(value * 10) / 10
}
