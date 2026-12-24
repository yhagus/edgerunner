import * as v from 'valibot'
import type { Schemas } from '~/api/api-client'

export type RunnerSettings = Schemas['RunnerSettingsView']

/** The API's limits, see api/runner/v1/runner_settings.proto. */
const maxRunners = 100
const maxTimeoutHours = 8
const maxModelCalls = 1000
const maxBudgetDollars = 10_000

const secondsPerHour = 3600

const timeoutSchema = v.pipe(
  v.string(),
  v.rawTransform(({ dataset, addIssue, NEVER }) => {
    const seconds = durationSeconds(dataset.value)
    if (seconds !== undefined) return seconds
    addIssue({ message: 'Write a time with its unit, such as 45 s, 15 min or 1 h 30 min' })
    return NEVER
  }),
  v.minValue(1, 'Use at least 1 second'),
  v.maxValue(maxTimeoutHours * secondsPerHour, `Use at most ${maxTimeoutHours} hours`),
)

function countSchema(max: number) {
  const message = `Use a whole number from 1 to ${max}`
  return v.pipe(
    v.number(message),
    v.integer(message),
    v.minValue(1, message),
    v.maxValue(max, message),
  )
}

const budgetMessage = `Use an amount from 0 to ${maxBudgetDollars}`

/** What a user enters, with timeouts as text, becomes what the API takes. */
export const runnerSettingsSchema = v.object({
  maxConcurrent: countSchema(maxRunners),
  turnTimeoutSeconds: timeoutSchema,
  runTimeoutSeconds: timeoutSchema,
  idleTimeoutSeconds: timeoutSchema,
  maxPromptTurns: countSchema(maxModelCalls),
  maxPromptBudgetUsd: v.pipe(
    v.number(budgetMessage),
    v.minValue(0, budgetMessage),
    v.maxValue(maxBudgetDollars, budgetMessage),
  ),
})

export type RunnerSettingsDraft = v.InferInput<typeof runnerSettingsSchema>
export type RunnerSettingsInput = v.InferOutput<typeof runnerSettingsSchema>

export function runnerSettingsDraft(settings: RunnerSettings): RunnerSettingsDraft {
  const { maxConcurrent, maxPromptBudgetUsd, maxPromptTurns } = settings
  return {
    maxConcurrent,
    maxPromptTurns,
    maxPromptBudgetUsd,
    turnTimeoutSeconds: editableDuration(settings.turnTimeoutSeconds),
    runTimeoutSeconds: editableDuration(settings.runTimeoutSeconds),
    idleTimeoutSeconds: editableDuration(settings.idleTimeoutSeconds),
  }
}

const settingNames = [
  'maxConcurrent',
  'turnTimeoutSeconds',
  'runTimeoutSeconds',
  'idleTimeoutSeconds',
  'maxPromptTurns',
  'maxPromptBudgetUsd',
] as const satisfies readonly (keyof RunnerSettingsInput)[]

/** Leaves out what stayed the same, so that nobody undoes what a colleague changed meanwhile. */
export function changedRunnerSettings(
  settings: RunnerSettings,
  input: RunnerSettingsInput,
): Partial<RunnerSettingsInput> {
  return Object.fromEntries(
    settingNames
      .filter((name) => input[name] !== settings[name])
      .map((name) => [name, input[name]]),
  )
}
