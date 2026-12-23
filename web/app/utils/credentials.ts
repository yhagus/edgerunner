import * as v from 'valibot'

// The API's limits, see api/auth/v1/auth.proto.
const passwordLength = { min: 8, max: 128 }

export const emailSchema = v.pipe(
  v.string(),
  v.trim(),
  v.email('Enter an email address, such as name@company.com'),
)

export const newPasswordSchema = v.pipe(
  v.string(),
  v.minLength(passwordLength.min, `Use at least ${passwordLength.min} characters`),
  v.maxLength(passwordLength.max, `Use at most ${passwordLength.max} characters`),
)

export const personNameSchema = v.pipe(v.string(), v.trim(), v.nonEmpty('Enter a name'))
