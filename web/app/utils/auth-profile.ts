import * as v from 'valibot'

/** Whose Auth Profiles: the ones of the whole team, or the user's own. */
export type AuthProfileScope = 'shared' | 'personal'

// The API's limits, see api/authprofile/v1/auth_profile.proto.
const nameLength = 100
const tokenLength = 8192
const allowedModelLimit = 50
const modelNamePattern = /^[A-Za-z0-9][A-Za-z0-9._:/@[\]-]{0,199}$/
const visibleAscii = /^[!-~]+$/

const nameSchema = v.pipe(
  v.string(),
  v.trim(),
  v.nonEmpty('Enter a name'),
  v.maxLength(nameLength, `Use at most ${nameLength} characters`),
)

// The API decides which addresses the agent may call and words the refusal.
const baseUrlSchema = v.pipe(
  v.string(),
  v.trim(),
  v.url('Enter a URL, such as https://gateway.company.com'),
)

const newTokenSchema = v.pipe(
  v.string(),
  v.trim(),
  v.nonEmpty('Enter the auth token'),
  v.regex(visibleAscii, 'A token has no spaces or special letters'),
  v.maxLength(tokenLength, `Use at most ${tokenLength} characters`),
)

const allowedModelsSchema = v.pipe(
  v.array(
    v.pipe(
      v.string(),
      v.regex(modelNamePattern, ({ input }) => `“${input}” is not a model name`),
    ),
  ),
  v.minLength(1, 'Add at least one model'),
  v.maxLength(allowedModelLimit, `Add at most ${allowedModelLimit} models`),
)

export const newAuthProfileSchema = v.object({
  name: nameSchema,
  baseUrl: baseUrlSchema,
  authToken: newTokenSchema,
  allowedModels: allowedModelsSchema,
  defaultModel: v.pipe(v.string(), v.nonEmpty('Choose the default model')),
})

export type AuthProfileInput = v.InferOutput<typeof newAuthProfileSchema>

/** Keeps the default model while it is allowed, and takes the only model there is. */
export function defaultModelOf(allowedModels: string[], current: string): string {
  if (allowedModels.includes(current)) return current
  const [first, ...others] = allowedModels
  return first !== undefined && others.length === 0 ? first : ''
}
