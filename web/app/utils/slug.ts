import * as v from 'valibot'

const slugPattern = /^[a-z0-9]+(-[a-z0-9]+)*$/

/** The API's rule for names that become a folder, a command or part of a tool's name. */
export function slugSchema(maxLength: number) {
  return v.pipe(
    v.string(),
    v.trim(),
    v.nonEmpty('Enter a name'),
    v.maxLength(maxLength, `Use at most ${maxLength} characters`),
    v.regex(slugPattern, 'Use lower-case letters, digits and single hyphens'),
  )
}

/** Suggests a slug for a readable name. Empty when the name has nothing to use. */
export function slugOf(name: string, maxLength: number): string {
  return name
    .normalize('NFKD')
    .replace(/\p{Mark}/gu, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-/, '')
    .slice(0, maxLength)
    .replace(/-$/, '')
}
