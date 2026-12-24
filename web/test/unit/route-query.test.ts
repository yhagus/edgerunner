import { describe, expect, it } from 'vitest'
import { queryPage, queryText, queryTexts } from '~/utils/route-query'

describe('parameters of an address', () => {
  it('leaves out what has no text', () => {
    expect(queryTexts(['a', null, '', 'b'])).toEqual(['a', 'b'])
    expect(queryText([null, 'b'])).toBe('b')
    expect(queryText(null)).toBeUndefined()
  })

  it.each([
    ['3', 3],
    ['2.7', 2],
    ['0', 1],
    ['-4', 1],
    ['last', 1],
    [undefined, 1],
  ])('takes "%s" for page %i', (page, expected) => {
    expect(queryPage({ ...(page && { page }) })).toBe(expected)
  })
})
