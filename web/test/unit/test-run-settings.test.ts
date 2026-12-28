import { describe, expect, it } from 'vitest'
import { testRunSettingsOf } from '~/utils/test-run-settings'

const environments = [
  { id: 'dev', isDefault: false },
  { id: 'stg', isDefault: true },
]

describe('Target Environment that the launch form starts with', () => {
  it.each([
    ['the default one without a draft', {}, 'stg'],
    ['the one of the draft', { targetEnvironmentId: 'dev' }, 'dev'],
    ['none after that of the draft was deleted', { targetEnvironmentName: 'prod' }, ''],
    ['none when that of the draft is unknown', { targetEnvironmentId: 'prod' }, ''],
  ])('is %s', (_, draft, expected) => {
    expect(testRunSettingsOf(draft, environments).targetEnvironmentId).toBe(expected)
  })
})
