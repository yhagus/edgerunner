import * as v from 'valibot'
import { nextActionLines } from './progress'

/** The API's limits, see api/project/v1/progress.proto. */
export const recommendationLimits = {
  summary: 2_000,
  actions: 20,
  action: 500,
} as const

export const recommendationSchema = v.object({
  status: v.picklist(
    ['ready', 'ready_with_conditions', 'not_ready', 'insufficient_evidence'],
    'Choose the recommendation',
  ),
  summary: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Give the reasons and risks'),
    v.maxLength(
      recommendationLimits.summary,
      `Use at most ${recommendationLimits.summary} characters`,
    ),
  ),
  nextActions: v.pipe(
    v.string(),
    v.check(
      (text) => nextActionLines(text).length <= recommendationLimits.actions,
      `List at most ${recommendationLimits.actions} actions`,
    ),
    v.check(
      (text) => nextActionLines(text).every((line) => line.length <= recommendationLimits.action),
      `Use at most ${recommendationLimits.action} characters per action`,
    ),
  ),
})
