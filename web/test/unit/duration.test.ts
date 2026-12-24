import { describe, expect, it } from 'vitest'
import { durationText } from '~/utils/duration'

describe('durationText', () => {
  it.each([
    [480, '480 ms'],
    [3_240, '3.2 s'],
    [59_970, '1 min 0 s'],
    [245_000, '4 min 5 s'],
    [4_320_000, '1 h 12 min'],
  ])('words %i ms as %s', (milliseconds, text) => {
    expect(durationText(milliseconds)).toBe(text)
  })
})
