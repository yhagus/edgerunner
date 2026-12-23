import { describe, expect, it } from 'vitest'
import { ApiError, describeError } from '~/api/api-error'

const emailTaken = new ApiError({
  statusCode: 409,
  errorCode: 'USER_EMAIL_TAKEN',
  message: 'Conflict',
})

describe('error wording', () => {
  it('prefers the wording of the feature', () => {
    const wording = describeError(emailTaken, { USER_EMAIL_TAKEN: 'That address is in use.' })

    expect(wording).toBe('That address is in use.')
  })

  it('reads the API error that useAsyncData wraps', () => {
    const limited = new ApiError({ statusCode: 429, errorCode: 'RATE_LIMITED', message: '' })
    const wrapped = new Error('[nuxt] fetch failed', { cause: limited })

    expect(describeError(wrapped)).toBe('Too many attempts. Wait a minute and try again.')
  })

  it('hides technical messages', () => {
    expect(describeError(new TypeError('x is undefined'))).toBe('Something went wrong. Try again.')
  })
})
