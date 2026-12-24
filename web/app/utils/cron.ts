/** When a Scheduled Run is due, as a user enters it. */
export interface CronSchedule {
  /** Five fields: minute, hour, day of the month, month and day of the week. */
  cron: string
  /** An IANA name, such as `Asia/Jakarta`. */
  timeZone: string
}

interface CronField {
  values: ReadonlySet<number>
  /** Written as `*`, which leaves the choice of the day to the other field. */
  isAny: boolean
}

interface CronFields {
  minute: CronField
  hour: CronField
  dayOfMonth: CronField
  month: CronField
  dayOfWeek: CronField
}

const minuteMilliseconds = 60_000
const dayMilliseconds = 24 * 60 * minuteMilliseconds
/** The server gives up after five years too. */
const searchedDays = 5 * 366

const monthNames = 'jan feb mar apr may jun jul aug sep oct nov dec'.split(' ')
const weekdayNames = 'sun mon tue wed thu fri sat'.split(' ')
const weekdays = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
const workingDays = '1,2,3,4,5'

/**
 * Returns the next times after `from` at which a schedule is due, to preview
 * them before it is saved. Without an answer, the expression or time zone is
 * not one that the server takes. Follows internal/biz/cron.go: a time that the
 * clocks skip is due when they move, one that they repeat is due the first
 * time, and with `*` for the hour every hour that passes counts.
 */
export function nextCronTimes(
  { cron, timeZone }: CronSchedule,
  count: number,
  from: Date = new Date(),
): Date[] | undefined {
  const fields = parseCron(cron)
  const clock = zoneClock(timeZone)
  if (!fields || !clock) return undefined

  const times: Date[] = []
  let latest = from.getTime()
  const today = startOfDay(clock.shownAt(latest))
  for (let index = 0; index < searchedDays; index += 1) {
    const day = today + index * dayMilliseconds
    if (!isDueOn(fields, new Date(day))) continue
    for (const time of dueTimes(fields, day, clock)) {
      if (time <= latest) continue
      times.push(new Date(time))
      if (times.length === count) return times
      latest = time
    }
  }
  return times
}

/** Words a common cron expression, such as "Every day at 02:00". */
export function cronText(cron: string): string | undefined {
  const fields = parseCron(cron)
  if (!fields?.month.isAny) return undefined
  const { minute, hour, dayOfMonth, dayOfWeek } = fields
  const isEveryDay = dayOfMonth.isAny && dayOfWeek.isAny

  if (hour.isAny) return isEveryDay ? minuteText(cron, minute) : undefined
  if (minute.values.size !== 1 || hour.values.size !== 1) return undefined
  const time = [...hour.values, ...minute.values]
    .map((value) => String(value).padStart(2, '0'))
    .join(':')
  if (isEveryDay) return `Every day at ${time}`
  if (dayOfMonth.isAny) return `${weekdayText([...dayOfWeek.values])} at ${time}`
  if (dayOfWeek.isAny && dayOfMonth.values.size === 1) {
    return `On day ${[...dayOfMonth.values].join()} of every month at ${time}`
  }
  return undefined
}

/** Words the minute of a schedule that is due in every hour. */
function minuteText(cron: string, { values, isAny }: CronField): string | undefined {
  if (isAny) return 'Every minute'
  if (values.size === 1) {
    const [minute] = values
    return minute === 0 ? 'Every hour' : `Every hour, ${minute} minutes past`
  }
  const step = Number(/^\*\/(\d+) /.exec(cron.trim())?.[1])
  // Other steps start again with each hour, so their last one is shorter.
  return 60 % step === 0 ? `Every ${step} minutes` : undefined
}

function weekdayText(days: number[]): string {
  const sorted = days.toSorted((a, b) => a - b)
  if (sorted.join() === workingDays) return 'Monday to Friday'
  const names = sorted.map((day) => weekdays[day] ?? '')
  return `Every ${new Intl.ListFormat('en').format(names)}`
}

/** Reads the expression like the server's parser, github.com/robfig/cron. */
function parseCron(cron: string): CronFields | undefined {
  const parts = cron.trim().split(/\s+/)
  if (parts.length !== 5) return undefined
  const [minutes = '', hours = '', daysOfMonth = '', months = '', daysOfWeek = ''] = parts
  const minute = parseField(minutes, 0, 59)
  const hour = parseField(hours, 0, 23)
  const dayOfMonth = parseField(daysOfMonth, 1, 31)
  const month = parseField(months, 1, 12, monthNames)
  const dayOfWeek = parseField(daysOfWeek, 0, 6, weekdayNames)
  if (!minute || !hour || !dayOfMonth || !month || !dayOfWeek) return undefined
  return { minute, hour, dayOfMonth, month, dayOfWeek }
}

function parseField(
  text: string,
  min: number,
  max: number,
  names: string[] = [],
): CronField | undefined {
  const values = new Set<number>()
  let isAny = false
  const valueOf = (word: string) => {
    const index = names.indexOf(word.toLowerCase())
    return index === -1 ? Number(word) : index + min
  }
  for (const range of text.split(',')) {
    const match = /^(?:[*?]|(\w+)(?:-(\w+))?)(?:\/(\d+))?$/.exec(range)
    if (!match) return undefined
    const [, first, last, stepText] = match
    const step = Number(stepText ?? 1)
    const start = first ? valueOf(first) : min
    const isOpen = !first || (!last && stepText !== undefined)
    const end = isOpen ? max : valueOf(last ?? first)
    // A word that is no number fails here too.
    if (!(start >= min && start <= end && end <= max && step >= 1)) return undefined
    for (let value = start; value <= end; value += step) values.add(value)
    isAny ||= !first && step === 1
  }
  return { values, isAny }
}

/** Whether the schedule is due on a day, given as its midnight in UTC. */
function isDueOn({ month, dayOfMonth, dayOfWeek }: CronFields, day: Date): boolean {
  if (!month.values.has(day.getUTCMonth() + 1)) return false
  const isDayOfMonth = dayOfMonth.values.has(day.getUTCDate())
  const isDayOfWeek = dayOfWeek.values.has(day.getUTCDay())
  // Two chosen days mean one or the other.
  if (dayOfMonth.isAny || dayOfWeek.isAny) return isDayOfMonth && isDayOfWeek
  return isDayOfMonth || isDayOfWeek
}

/** The moments of a day at which the schedule is due, in order. */
function* dueTimes({ minute, hour }: CronFields, day: number, clock: ZoneClock) {
  if (hour.isAny) {
    const end = clock.momentOf(day + dayMilliseconds)
    for (let time = clock.momentOf(day); time < end; time += minuteMilliseconds) {
      if (minute.values.has(new Date(clock.shownAt(time)).getUTCMinutes())) yield time
    }
    return
  }
  for (let minuteOfDay = 0; minuteOfDay < 24 * 60; minuteOfDay += 1) {
    if (hour.values.has(Math.floor(minuteOfDay / 60)) && minute.values.has(minuteOfDay % 60)) {
      yield clock.momentOf(day + minuteOfDay * minuteMilliseconds)
    }
  }
}

function startOfDay(shown: number): number {
  return Math.floor(shown / dayMilliseconds) * dayMilliseconds
}

/** The clocks of a time zone. What they show is written as if it was UTC. */
interface ZoneClock {
  shownAt: (moment: number) => number
  /** The first moment at which the clocks show a time, or at which they skip it. */
  momentOf: (shown: number) => number
}

function zoneClock(timeZone: string): ZoneClock | undefined {
  const format = clockFormat(timeZone)
  if (!format) return undefined

  const shownAt = (moment: number) => {
    const parts = new Map(format.formatToParts(moment).map(({ type, value }) => [type, value]))
    const numberOf = (type: Intl.DateTimeFormatPartTypes) => Number(parts.get(type))
    return Date.UTC(
      numberOf('year'),
      numberOf('month') - 1,
      numberOf('day'),
      numberOf('hour'),
      numberOf('minute'),
    )
  }
  const offsetAt = (moment: number) =>
    shownAt(moment) - Math.floor(moment / minuteMilliseconds) * minuteMilliseconds

  function momentOf(shown: number): number {
    // Clocks move at most once within these two days.
    let before = shown - dayMilliseconds
    let after = shown + dayMilliseconds
    const earlierOffset = offsetAt(before)
    const moments = [shown - earlierOffset, shown - offsetAt(after)]
    const matching = moments.filter((moment) => shownAt(moment) === shown)
    if (matching.length > 0) return Math.min(...matching)

    // Skipped, so look for the minute in which the clocks move.
    while (after - before > minuteMilliseconds) {
      const minutes = Math.floor((after - before) / minuteMilliseconds / 2)
      const middle = before + minutes * minuteMilliseconds
      if (offsetAt(middle) === earlierOffset) before = middle
      else after = middle
    }
    return after
  }

  return { shownAt, momentOf }
}

function clockFormat(timeZone: string): Intl.DateTimeFormat | undefined {
  try {
    return new Intl.DateTimeFormat('en-US', {
      timeZone,
      hourCycle: 'h23',
      year: 'numeric',
      month: 'numeric',
      day: 'numeric',
      hour: 'numeric',
      minute: 'numeric',
    })
  } catch {
    // This browser does not know the time zone.
    return undefined
  }
}
