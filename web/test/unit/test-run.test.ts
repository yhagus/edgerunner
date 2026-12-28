import { describe, expect, it } from 'vitest'
import { testRunControlNote } from '~/utils/test-run'

describe('note on who controls a Test Run', () => {
  const launchedBy = { id: 'u1', name: 'Quinn Engineer' }

  it('names the owner of a live Test Run to everybody else', () => {
    const run = { status: 'running', launchedBy }

    expect(testRunControlNote(run, 'u2')).toBe('Only its owner, Quinn Engineer, can control it.')
    expect(testRunControlNote(run, 'u1')).toBeUndefined()
  })

  it('says that nobody controls a live Test Run without an owner', () => {
    expect(testRunControlNote({ status: 'queued', launchedBy: null }, 'u2')).toBe(
      'It has no owner, so it is read-only.',
    )
  })

  it('is silent once nothing is left to control', () => {
    expect(testRunControlNote({ status: 'failed', launchedBy }, 'u2')).toBeUndefined()
    expect(testRunControlNote({ status: 'failed', launchedBy: null }, 'u2')).toBeUndefined()
  })
})
