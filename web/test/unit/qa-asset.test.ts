import { describe, expect, it } from 'vitest'
import { editObstacle, lineSeparatorOf } from '~/utils/qa-asset'
import { qaAssetLink, qaAssetViewOf } from '~/utils/qa-asset-link'

describe('qaAssetLink', () => {
  it('leads to lines of a file at a commit', () => {
    const link = qaAssetLink('p1', {
      ref: '4f2a91c',
      path: 'tests/api/cart.spec.ts',
      lines: { start: 3, end: 8 },
    })

    expect(link).toEqual({
      path: '/projects/p1/qa-assets',
      query: { ref: '4f2a91c', path: 'tests/api/cart.spec.ts', line: '3-8' },
    })
  })
})

describe('qaAssetViewOf', () => {
  it.each([
    { view: 'files', ref: '4f2a91c', path: 'a.ts', lines: { start: 3, end: 8 } },
    { view: 'edit', path: 'a.ts' },
    { view: 'new', path: 'tests/api' },
    { view: 'commits', path: 'tests' },
    { view: 'commit', commit: '4f2a91c', path: 'a.ts' },
  ] as const)('reads back a link to $view', (view) => {
    expect(qaAssetViewOf(qaAssetLink('p1', view).query)).toEqual(view)
  })

  it('shows the files when there is nothing to edit or compare', () => {
    expect(qaAssetViewOf({ view: 'edit' })).toEqual({ view: 'files' })
    expect(qaAssetViewOf({ view: 'compare', path: 'a.ts' })).toEqual({
      view: 'files',
      path: 'a.ts',
    })
  })
})

describe('editObstacle', () => {
  const file = { kind: 'file', binary: false, truncated: false, content: 'é\n', size: 3 }

  it('lets complete UTF-8 text be edited', () => {
    expect(editObstacle(file)).toBeUndefined()
  })

  it('protects a file whose bytes the API had to replace', () => {
    // One Latin-1 byte arrives as U+FFFD, which has three.
    expect(editObstacle({ ...file, content: '\uFFFD\n', size: 2 })).toMatch('not UTF-8')
  })

  it.each([
    [{ binary: true, content: '' }, 'Binary'],
    [{ truncated: true }, 'too large'],
    [{ kind: 'symlink' }, 'link'],
  ])('refuses %o', (change, reason) => {
    expect(editObstacle({ ...file, ...change })).toMatch(reason)
  })
})

describe('lineSeparatorOf', () => {
  it.each([
    ['', '\n'],
    ['one', '\n'],
    ['one\ntwo\n', '\n'],
    ['one\r\ntwo\r\n', '\r\n'],
    ['\r\none\r\n', '\r\n'],
    // Splitting at the line feed alone keeps every carriage return as it is.
    ['one\r\ntwo\n', '\n'],
    ['\none\r\n', '\n'],
  ])('keeps the line endings of %j', (text, separator) => {
    expect(lineSeparatorOf(text)).toBe(separator)
  })
})
