import * as v from 'valibot'
import { describe, expect, it } from 'vitest'
import { newSecretSchema } from '~/utils/environment-secret'

function problemsOf(input: { key: string; value: string }): string[] {
  const { issues } = v.safeParse(newSecretSchema, input)
  return (issues ?? []).map(({ message }) => message)
}

describe('newSecretSchema', () => {
  it.each(['QA_PASSWORD', 'PATHOLOGY_LOGIN', 'MY_NODE_TOKEN'])('accepts the key %s', (key) => {
    expect(problemsOf({ key, value: 's3cret' })).toEqual([])
  })

  it.each([
    ['', 'Enter a key name'],
    ['qa_password', 'Use upper-case letters, digits and _, starting with a letter'],
    ['2FA_CODE', 'Use upper-case letters, digits and _, starting with a letter'],
    ['BASE_URL', 'The platform or the test process uses BASE_URL itself. Try QA_BASE_URL'],
    [
      'NODE_OPTIONS',
      'Names starting with NODE_ belong to the platform or the test process. Try QA_NODE_OPTIONS',
    ],
  ])('refuses the key %j', (key, problem) => {
    // The form shows the first one.
    expect(problemsOf({ key, value: 's3cret' })[0]).toBe(problem)
  })

  it('counts the size of a value in bytes, as the API does', () => {
    expect(problemsOf({ key: 'TOKEN', value: 'é'.repeat(8_192) })).toEqual([])
    expect(problemsOf({ key: 'TOKEN', value: 'é'.repeat(8_193) })).toEqual(['Use at most 16 KiB'])
  })

  it('keeps spaces around a value', () => {
    expect(v.parse(newSecretSchema, { key: 'TOKEN', value: ' s3cret ' }).value).toBe(' s3cret ')
  })
})
