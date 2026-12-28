import { describe, expect, it } from 'vitest'
import { costText, usageGroupName, usagePeriodOf, usageTimeRange } from '~/utils/usage'

const now = new Date(2026, 11, 24, 15, 30)
const localMidnight = (month: number, day: number) => new Date(2026, month - 1, day).toISOString()

describe('period of the usage', () => {
  it.each([
    ['the last 30 days without a choice', {}, localMidnight(11, 25), undefined],
    ['whole days of a preset, today included', { period: '7d' }, localMidnight(12, 18), undefined],
    ['everything', { period: 'all' }, undefined, undefined],
    [
      'own dates, the last day included',
      { from: '2026-11-30', to: '2026-12-01' },
      localMidnight(11, 30),
      localMidnight(12, 2),
    ],
    [
      'the default for dates that make no sense',
      { from: '2026-12-05', to: '2026-12-01' },
      localMidnight(11, 25),
      undefined,
    ],
  ])('covers %s', (_, query, from, to) => {
    expect(usageTimeRange(usagePeriodOf(query), now)).toEqual({ from, to })
  })
})

describe('names in the usage', () => {
  const id = '0193f2a0-1111-7000-8000-0000deadbeef'

  it.each([
    ['project', { id, name: 'Shop', deleted: false }, 'Shop'],
    ['project', { id, name: '', deleted: true }, 'Deleted Project deadbeef'],
    ['user', { id, name: '', deleted: true }, 'Deleted user deadbeef'],
    ['user', { id: '', name: '', deleted: true }, 'Users deleted before their turns started'],
    ['chat_thread', { id, name: '', deleted: false }, 'Chat Thread deadbeef'],
    ['chat_thread', { id: '', name: '', deleted: false }, 'Other Chat Threads'],
  ] as const)('names a %s %j', (grouping, group, name) => {
    expect(usageGroupName(grouping, group)).toBe(name)
  })
})

it.each([
  [null, 'Unknown'],
  [{ usd: 0 }, '$0.00'],
  [{ usd: 0.004 }, 'under $0.01'],
  [{ usd: 1234.5 }, '$1,234.50'],
])('words the cost %j as %s', (cost, text) => {
  expect(costText(cost)).toBe(text)
})
