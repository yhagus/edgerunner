import type { Schemas } from '~/api/api-client'

export type RunPreset = Schemas['RunPresetView']
export type CaptureSettings = Schemas['CaptureSettings']

/** The API's limit, see api/project/v1/run_preset.proto. */
export const maxPresetDescriptionLength = 500

/** Wording for the codes that Run Presets can answer with. */
export const runPresetErrors = {
  RUN_PRESET_NAME_TAKEN: 'Another Run Preset of this Project has this name.',
  RUN_PRESET_LIMIT_REACHED:
    'This Project has 100 Run Presets, the most possible. Delete one that is no longer needed first.',
  RUN_PRESET_ENVIRONMENT_MISSING:
    'The Target Environment of this Run Preset was deleted. Edit the Run Preset and choose another one.',
  RUN_PRESET_AUTH_STATE_MISSING:
    'The Browser Auth State of this Run Preset was deleted. Edit the Run Preset and choose another one, or none to test signed out.',
  RUN_PRESET_IN_USE:
    'Scheduled Runs launch this Run Preset. Give them another one or delete them first.',
}

/** When a trace, a video or screenshots are recorded. */
const captureLabels = {
  project_default: 'As the Project configures',
  on: 'Always',
  on_failure: 'Only on failure',
  off: 'Never',
} as const
export type CaptureChoice = keyof typeof captureLabels
export type CaptureChoices = Record<keyof CaptureSettings, CaptureChoice>

export const captureChoices = ['project_default', 'on', 'on_failure', 'off'] as const
export const captureItems = captureChoices.map((value) => ({ value, label: captureLabels[value] }))

function captureChoiceOf(value: string | undefined): CaptureChoice {
  return captureChoices.find((choice) => choice === value) ?? 'project_default'
}

/** Follows the Project where nothing, or nothing known, is chosen. */
export function captureChoicesOf({
  trace,
  video,
  screenshots,
}: Partial<CaptureSettings>): CaptureChoices {
  return {
    trace: captureChoiceOf(trace),
    video: captureChoiceOf(video),
    screenshots: captureChoiceOf(screenshots),
  }
}

/** Names what differs from the Playwright configuration: "Traces always, videos never". */
export function captureText(capture: CaptureSettings): string {
  const chosen = [
    { name: 'traces', choice: captureChoiceOf(capture.trace) },
    { name: 'videos', choice: captureChoiceOf(capture.video) },
    { name: 'screenshots', choice: captureChoiceOf(capture.screenshots) },
  ]
    .filter(({ choice }) => choice !== 'project_default')
    .map(({ name, choice }) => `${name} ${captureLabels[choice].toLowerCase()}`)
    .join(', ')
  return chosen ? chosen.charAt(0).toUpperCase() + chosen.slice(1) : captureLabels.project_default
}
