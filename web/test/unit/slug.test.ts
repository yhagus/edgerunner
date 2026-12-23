import { describe, expect, it } from 'vitest'
import { slugOf } from '~/utils/slug'

describe('slugOf', () => {
  it.each([
    ['Rights Engine', 'rights-engine'],
    ['  Café & Bar (v2) ', 'cafe-bar-v2'],
    ['日本', ''],
  ])('turns %j into %j', (name, slug) => {
    expect(slugOf(name, 50)).toBe(slug)
  })

  it('does not end a shortened name with a hyphen', () => {
    expect(slugOf('Rights Engine', 7)).toBe('rights')
  })
})
