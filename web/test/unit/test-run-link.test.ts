import { describe, expect, it } from 'vitest'
import { newTestRunLink, testRunDraftOf } from '~/utils/test-run-link'

describe('link to the launch form', () => {
  it('fills in the form', () => {
    const { query } = newTestRunLink('p1', {
      environmentId: 'e1',
      mode: 'ui_live',
      files: ['tests/api/cart.spec.ts'],
      tags: ['@smoke', '@cart'],
      retries: 2,
      isSlowMotion: true,
    })

    expect(testRunDraftOf(query ?? {})).toEqual({
      environmentId: 'e1',
      mode: 'ui_live',
      files: ['tests/api/cart.spec.ts'],
      tags: ['@smoke', '@cart'],
      retries: 2,
      isSlowMotion: true,
    })
  })

  it('ignores what makes no sense', () => {
    const query = { mode: 'exploratory', retries: '-1', file: [null, ''], tag: null }

    expect(testRunDraftOf(query)).toEqual({ files: [], tags: [] })
  })
})
