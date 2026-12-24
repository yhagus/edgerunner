import * as v from 'valibot'

/** The API's rule, see api/project/v1/test_run.proto. */
export const testTagSchema = v.pipe(
  v.string(),
  v.regex(
    /^@[A-Za-z0-9_:./-]{1,60}$/,
    'A tag has letters, digits and _ : . / - after its @, at most 60',
  ),
)

/** Playwright tags start with an @. */
export function withAtSign(tag: string): string {
  const name = tag.trim()
  return name.startsWith('@') ? name : `@${name}`
}
