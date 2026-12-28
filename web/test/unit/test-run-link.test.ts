import { describe, expect, it } from 'vitest'
import { newRunPresetLink, newTestRunLink, testRunDraftOf } from '~/utils/test-run-link'

describe('link to the launch form', () => {
  it.each(['a1', ''])('names a Browser Auth State, also a deleted one (ID "%s")', (id) => {
    const { query } = newTestRunLink('p1', { authState: { id, label: 'Admin' } })

    expect(testRunDraftOf(query ?? {}).authState).toEqual({ id, label: 'Admin' })
  })

  it('names a Target Environment that was deleted', () => {
    const { query } = newTestRunLink('p1', {
      targetEnvironmentId: '',
      targetEnvironmentName: 'stg',
    })

    expect(testRunDraftOf(query ?? {})).toMatchObject({ targetEnvironmentName: 'stg' })
  })

  it('fills in the form', () => {
    const { query } = newTestRunLink('p1', {
      targetEnvironmentId: 'e1',
      mode: 'ui_live',
      files: ['tests/api/cart.spec.ts'],
      tags: ['@smoke', '@cart'],
      retries: 2,
      slowMotionMs: 300,
      capture: { trace: 'on_failure', video: 'off', screenshots: 'on' },
    })

    expect(testRunDraftOf(query ?? {})).toEqual({
      targetEnvironmentId: 'e1',
      mode: 'ui_live',
      files: ['tests/api/cart.spec.ts'],
      tags: ['@smoke', '@cart'],
      retries: 2,
      slowMotionMs: 300,
      capture: { trace: 'on_failure', video: 'off', screenshots: 'on' },
    })
  })

  it('keeps the refs of the code for a Test Run only', () => {
    const branchOverrides = { r1: 'feature/login', r2: 'refs/tags/v1:2' }

    expect(testRunDraftOf(newTestRunLink('p1', { branchOverrides }).query ?? {})).toMatchObject({
      branchOverrides,
    })
    expect(newRunPresetLink('p1', { branchOverrides }).query).toEqual({})
  })

  it('ignores what makes no sense', () => {
    const query = {
      mode: 'exploratory',
      slow: '2001',
      trace: 'sometimes',
      retries: '-1',
      file: [null, ''],
      tag: null,
      ref: ['r1', ':main', 'r2:'],
    }

    expect(testRunDraftOf(query)).toEqual({ files: [], tags: [] })
  })
})
