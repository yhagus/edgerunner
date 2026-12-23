import * as v from 'valibot'

/** The API's limit for the names of Projects and what belongs to them. */
const nameLength = 100

export const nameSchema = v.pipe(
  v.string(),
  v.trim(),
  v.nonEmpty('Enter a name'),
  v.maxLength(nameLength, `Use at most ${nameLength} characters`),
)
