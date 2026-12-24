import { describe, expect, it } from 'vitest'
import { isTooLargeForTestRun, sliceDraft } from '~/utils/test-spec'

const paths = ['tests/browser/cart.spec.ts']

describe('Test Run of a filtered list of Test Specs', () => {
  it('leaves the paths out when the mode and tags say it all', () => {
    expect(sliceDraft({ kind: 'api', tags: ['@smoke'] }, paths)).toEqual({
      mode: 'api_only',
      tags: ['@smoke'],
    })
  })

  it.each([{ kind: 'browser' as const }, { search: 'cart' }])(
    'names the paths for %o',
    (filter) => {
      expect(sliceDraft(filter, paths)).toMatchObject({ mode: 'ui_headless', files: paths })
    },
  )

  it('has a limit only where it names paths', () => {
    expect(isTooLargeForTestRun({ search: 'cart' }, 200)).toBe(false)
    expect(isTooLargeForTestRun({ search: 'cart' }, 201)).toBe(true)
    expect(isTooLargeForTestRun({ tags: ['@smoke'] }, 201)).toBe(false)
  })
})
