import { describe, expect, it } from 'vitest'
import { cronText, nextCronTimes } from '~/utils/cron'

interface Example {
  name: string
  cron: string
  timeZone: string
  from: string
  /** UTC. */
  times: string[]
}

// The server decides when a Scheduled Run is due. The preview has to agree with
// it, so these are the examples of TestCronTimes in tests/cron/cron_test.go. In
// New York, 2026-03-08 has no 02:00 to 02:59, and 2026-11-01 has 01:00 to 01:59
// twice. On Lord Howe Island the clock moves by half an hour, on 2026-10-04.
const examples: Example[] = [
  {
    name: 'every weekday at a local time',
    cron: '30 2 * * 1-5',
    timeZone: 'Asia/Jakarta',
    from: '2026-01-02T00:00Z',
    times: ['2026-01-04T19:30Z', '2026-01-05T19:30Z'],
  },
  {
    name: 'names of days',
    cron: '0 9 * * MON',
    timeZone: 'UTC',
    from: '2026-01-01T00:00Z',
    times: ['2026-01-05T09:00Z', '2026-01-12T09:00Z'],
  },
  {
    name: 'summer and winter keep the local time',
    cron: '0 6 7,8,9 3 *',
    timeZone: 'America/New_York',
    from: '2026-03-01T00:00Z',
    times: ['2026-03-07T11:00Z', '2026-03-08T10:00Z', '2026-03-09T10:00Z'],
  },
  {
    name: 'a skipped time runs once, when the clock has moved',
    cron: '0,30 2 * * *',
    timeZone: 'America/New_York',
    from: '2026-03-08T05:00Z',
    times: ['2026-03-08T07:00Z', '2026-03-09T06:00Z'],
  },
  {
    name: 'a skipped time and the one it moves to are one',
    cron: '0 2,3 * * *',
    timeZone: 'America/New_York',
    from: '2026-03-08T05:00Z',
    times: ['2026-03-08T07:00Z', '2026-03-09T06:00Z'],
  },
  {
    name: 'a repeated time runs the first time',
    cron: '30 1 * * *',
    timeZone: 'America/New_York',
    from: '2026-11-01T04:00Z',
    times: ['2026-11-01T05:30Z', '2026-11-02T06:30Z'],
  },
  {
    name: 'asked during the repeated hour',
    cron: '45 1 * * *',
    timeZone: 'America/New_York',
    from: '2026-11-01T06:10Z',
    times: ['2026-11-02T06:45Z'],
  },
  {
    name: 'every hour goes by elapsed time',
    cron: '0 * * * *',
    timeZone: 'America/New_York',
    from: '2026-11-01T04:30Z',
    times: ['2026-11-01T05:00Z', '2026-11-01T06:00Z', '2026-11-01T07:00Z'],
  },
  {
    name: 'every hour has no gap',
    cron: '*/30 * * * *',
    timeZone: 'America/New_York',
    from: '2026-03-08T06:30Z',
    times: ['2026-03-08T07:00Z', '2026-03-08T07:30Z'],
  },
  {
    name: 'a change by half an hour',
    cron: '10,40 2 * * *',
    timeZone: 'Australia/Lord_Howe',
    from: '2026-10-03T14:00Z',
    times: ['2026-10-03T15:30Z', '2026-10-03T15:40Z', '2026-10-04T15:10Z'],
  },
  {
    name: 'a leap day',
    cron: '0 0 29 2 *',
    timeZone: 'UTC',
    from: '2026-01-01T00:00Z',
    times: ['2028-02-29T00:00Z'],
  },
  {
    name: 'a day of the month or of the week, when both are set',
    cron: '0 0 13 * 5',
    timeZone: 'UTC',
    from: '2026-02-07T00:00Z',
    times: ['2026-02-13T00:00Z', '2026-02-20T00:00Z'],
  },
  {
    name: 'steps from a value, and in a range',
    cron: '50/5 8-12/2 * * *',
    timeZone: 'UTC',
    from: '2026-01-01T08:51Z',
    times: ['2026-01-01T08:55Z', '2026-01-01T10:50Z', '2026-01-01T10:55Z'],
  },
]

describe('next times of a cron expression', () => {
  it.each(examples)('$name', ({ cron, timeZone, from, times }) => {
    const next = nextCronTimes({ cron, timeZone }, times.length, new Date(from))

    expect(next).toEqual(times.map((time) => new Date(time)))
  })

  it.each([
    ['too few fields', '* * * *'],
    ['seconds', '0 0 * * * *'],
    ['a minute that does not exist', '60 * * * *'],
    ['a range that runs backwards', '30-10 * * * *'],
    ['Sunday as 7, which the server refuses', '0 0 * * 7'],
    ['a shortcut', '@daily'],
    ['words', 'every day at noon now'],
  ])('refuses %s', (_name, cron) => {
    expect(nextCronTimes({ cron, timeZone: 'UTC' }, 1)).toBeUndefined()
  })

  it('has none for a date that never comes', () => {
    expect(nextCronTimes({ cron: '0 0 31 2 *', timeZone: 'UTC' }, 1)).toEqual([])
  })
})

describe('cron expression in words', () => {
  it.each([
    ['0 * * * *', 'Every hour'],
    ['15 * * * *', 'Every hour, 15 minutes past'],
    ['*/10 * * * *', 'Every 10 minutes'],
    ['0 2 * * *', 'Every day at 02:00'],
    ['30 6 * * 1-5', 'Monday to Friday at 06:30'],
    ['0 6 * * MON', 'Every Monday at 06:00'],
    ['0 6 1 * *', 'On day 1 of every month at 06:00'],
  ])('%s: %s', (cron, words) => {
    expect(cronText(cron)).toBe(words)
  })

  it('leaves the others to the expression itself', () => {
    expect(cronText('0 2 1 * 1')).toBeUndefined()
    expect(cronText('*/7 * * * *')).toBeUndefined()
  })
})
