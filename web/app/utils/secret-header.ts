import * as v from 'valibot'

/** The API's limits for the headers of a Remote MCP server or a webhook. */
export const maxSecretHeaders = 20
const headerNameLength = 100
const headerValueLength = 8192

/** A header with a key that stays the same while others are removed. */
export interface EditableHeader {
  key: string
  name: string
  value: string
}

export const secretHeaderSchema = v.object({
  name: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a name'),
    v.maxLength(headerNameLength, `Use at most ${headerNameLength} characters`),
    v.regex(/^[A-Za-z0-9!#$%&'*+.^_`|~-]+$/, 'Use letters, digits and hyphens'),
  ),
  value: v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a value'),
    v.maxLength(headerValueLength, `Use at most ${headerValueLength} characters`),
    v.regex(/^[ -~]+$/, 'Use letters, digits and symbols of a US keyboard'),
  ),
})

/** Empty fields for headers whose values the user has to enter. */
export function emptyHeaders(names: string[]): EditableHeader[] {
  return names.map((name) => ({ key: crypto.randomUUID(), name, value: '' }))
}
