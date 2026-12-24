import { describe, expect, it } from 'vitest'
import { durationSeconds, durationText, editableDuration } from '~/utils/duration'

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

describe('durationSeconds', () => {
  it.each([
    ['15 min', 900],
    ['1 h 30 min', 5400],
    ['1h30m', 5400],
    ['1.5 hours', 5400],
    ['90 seconds', 90],
    [' 2 Minutes 5s ', 125],
  ])('reads %j', (text, seconds) => {
    expect(durationSeconds(text)).toBe(seconds)
  })

  it.each(['', '15', 'soon', '15 min soon', '-5 min', '0.5 s'])('does not accept %j', (text) => {
    expect(durationSeconds(text)).toBeUndefined()
  })
})

it.each([
  [45, '45 s'],
  [900, '15 min'],
  [5400, '1 h 30 min'],
  [28_800, '8 h'],
  [3_661, '1 h 1 min 1 s'],
])('writes %i seconds as %s for editing', (seconds, text) => {
  expect(editableDuration(seconds)).toBe(text)
})
