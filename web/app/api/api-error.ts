import type { components } from './schema.gen'

type ApiFailure = components['schemas']['ApiFailure']

/** A request that the API refused, or that never reached it. */
export class ApiError extends Error {
  /** HTTP status, or 0 when no usable answer arrived. */
  readonly status: number
  /** Stable code to branch on, such as `USER_EMAIL_TAKEN`. */
  readonly code: string
  /** Validation messages by request field. */
  readonly fields: ReadonlyArray<{ field: string; errors: string[] }>

  constructor(failure: ApiFailure, options?: ErrorOptions) {
    super(failure.message, options)
    this.name = 'ApiError'
    this.status = failure.statusCode
    this.code = failure.errorCode
    this.fields = failure.details ?? []
  }
}

export const unreachableCode = 'UNREACHABLE'

export function unreachable(cause: unknown): ApiError {
  return new ApiError(
    { statusCode: 0, errorCode: unreachableCode, message: 'No answer from the server' },
    { cause },
  )
}

/** Reads the failure body, or describes an answer that is not the API's. */
export async function failureOf(response: Response): Promise<ApiError> {
  const body: unknown = await response.json().catch(() => undefined)
  if (isApiFailure(body)) return new ApiError(body)
  return new ApiError({
    statusCode: response.status,
    errorCode: 'UNEXPECTED_RESPONSE',
    message: `Unexpected response with status ${response.status}`,
  })
}

function isApiFailure(body: unknown): body is ApiFailure {
  return (
    typeof body === 'object' &&
    body !== null &&
    'statusCode' in body &&
    typeof body.statusCode === 'number' &&
    'errorCode' in body &&
    typeof body.errorCode === 'string' &&
    'message' in body &&
    typeof body.message === 'string'
  )
}

const messages: Record<string, string> = {
  [unreachableCode]: 'The server cannot be reached. Check your connection and try again.',
  AUTH_FORBIDDEN: 'Your role does not allow this.',
  AUTH_UNAUTHENTICATED: 'Your Login Session has ended. Sign in again.',
  NOT_FOUND: 'This no longer exists. Someone may have removed it.',
  RATE_LIMITED: 'Too many attempts. Wait a minute and try again.',
  SERVICE_UNAVAILABLE: 'The server is temporarily unavailable. Try again shortly.',
  VALIDATION_FAILED: 'Some fields need attention.',
}

/**
 * Explains a failure to the user. `messagesByCode` adds wording for the codes
 * that one feature can receive.
 */
export function describeError(error: unknown, messagesByCode: Record<string, string> = {}): string {
  const fallback = 'Something went wrong. Try again.'
  if (!(error instanceof ApiError)) return fallback
  return messagesByCode[error.code] ?? messages[error.code] ?? fallback
}

/** Validation failures in the form that UForm's `setErrors` takes. */
export function formErrors(error: unknown): { name: string; message: string }[] {
  if (!(error instanceof ApiError)) return []
  return error.fields.map(({ field, errors }) => ({ name: field, message: errors.join('. ') }))
}
