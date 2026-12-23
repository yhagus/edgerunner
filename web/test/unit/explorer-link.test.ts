import { describe, expect, it } from 'vitest'
import { explorerLink, explorerViewOf } from '~/utils/explorer-link'

describe('explorerLink', () => {
  it('leads to a line of a file', () => {
    const link = explorerLink('p1', 'r1', {
      ref: 'feature/login',
      path: 'src/cart.ts',
      lines: { start: 12, end: 12 },
    })

    expect(link).toEqual({
      path: '/projects/p1/explorer',
      query: { repo: 'r1', ref: 'feature/login', path: 'src/cart.ts', line: '12' },
    })
  })

  it('leads to a range of lines', () => {
    const { query } = explorerLink('p1', 'r1', { path: 'a.ts', lines: { start: 3, end: 8 } })

    expect(query).toEqual({ repo: 'r1', path: 'a.ts', line: '3-8' })
  })
})

describe('explorerViewOf', () => {
  it.each([
    { view: 'files', ref: 'main', path: 'src/a.ts', lines: { start: 3, end: 8 } },
    { view: 'commits', ref: 'main', path: 'src' },
    { view: 'commit', commit: '4f2a91c', ref: 'main', path: 'src/a.ts' },
    { view: 'compare', base: 'main', ref: 'staging', path: 'src' },
  ] as const)('reads back a link to $view', (view) => {
    expect(explorerViewOf(explorerLink('p1', 'r1', view).query)).toEqual(view)
  })

  it('puts the lines of a reversed range in order', () => {
    expect(explorerViewOf({ path: 'a.ts', line: '8-3' })).toMatchObject({
      lines: { start: 3, end: 8 },
    })
  })

  it.each(['0', 'abc', '1-', '-4', '3-8-9', '1.5'])('ignores the malformed line "%s"', (line) => {
    expect(explorerViewOf({ path: 'a.ts', line })).toEqual({ view: 'files', path: 'a.ts' })
  })

  it('shows the files when the view is unknown or lacks its commit', () => {
    expect(explorerViewOf({ view: 'blame', ref: 'main' })).toEqual({ view: 'files', ref: 'main' })
    expect(explorerViewOf({ view: 'commit', ref: 'main' })).toEqual({ view: 'files', ref: 'main' })
  })

  it('finds a path with slashes around it', () => {
    expect(explorerViewOf({ path: '/src/pages/' })).toEqual({ view: 'files', path: 'src/pages' })
  })
})
