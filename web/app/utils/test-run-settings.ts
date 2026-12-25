import * as v from 'valibot'
import { formErrors } from '~/api/api-error'
import { maxTestRunFiles, maxTestRunRetries, maxTestRunTags } from './test-run'
import type { TestRunDraft } from './test-run-link'
import { testTagSchema } from './test-tag'

/** What a Test Run and a Run Preset have in common, for `<TestRunSettingsFields>`. */
export const testRunSettingsSchema = v.object({
  targetEnvironmentId: v.pipe(v.string(), v.nonEmpty('Choose a Target Environment')),
  authState: v.nullable(
    v.pipe(
      v.object({ id: v.string(), label: v.string() }),
      v.check(({ id }) => id !== '', 'Choose another Browser Auth State, or none'),
    ),
  ),
  mode: v.picklist(['ui_headless', 'ui_live', 'api_only']),
  isSlowMotion: v.boolean(),
  files: v.pipe(
    v.array(v.string()),
    v.maxLength(maxTestRunFiles, `Choose at most ${maxTestRunFiles} Test Specs`),
  ),
  tags: v.pipe(
    v.array(testTagSchema),
    v.maxLength(maxTestRunTags, `Use at most ${maxTestRunTags} tags`),
  ),
  retries: v.pipe(v.number(), v.integer(), v.minValue(0), v.maxValue(maxTestRunRetries)),
})
export type TestRunSettings = v.InferOutput<typeof testRunSettingsSchema>

/** What a form starts with. Without a known Target Environment, it suggests the default one. */
export function testRunSettingsOf(
  draft: TestRunDraft,
  environments: { id: string; isDefault: boolean }[],
): TestRunSettings {
  const environment =
    environments.find(({ id }) => id === draft.targetEnvironmentId) ??
    environments.find(({ isDefault }) => isDefault) ??
    environments[0]
  return {
    targetEnvironmentId: environment?.id ?? '',
    authState: (environment?.id === draft.targetEnvironmentId && draft.authState) || null,
    mode: draft.mode ?? 'ui_headless',
    isSlowMotion: draft.isSlowMotion ?? false,
    files: draft.files ?? [],
    tags: draft.tags ?? [],
    retries: Math.min(draft.retries ?? 0, maxTestRunRetries),
  }
}

/** The API names the items of a list, such as `files.0`, and the form only the list. */
export function testRunSettingsErrors(error: unknown): { name?: string; message: string }[] {
  return formErrors(error).map(({ name, message }) => {
    const [field] = name.split('.', 1)
    return { name: field === 'authStateId' ? 'authState' : field, message }
  })
}
