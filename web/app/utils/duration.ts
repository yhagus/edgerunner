const millisecondsPerSecond = 1000
const secondsPerMinute = 60
const minutesPerHour = 60

/** Words how long something took: "480 ms", "3.2 s", "4 min 5 s" or "1 h 12 min". */
export function durationText(milliseconds: number): string {
  if (milliseconds < millisecondsPerSecond) return `${Math.round(milliseconds)} ms`
  const seconds = Number((milliseconds / millisecondsPerSecond).toFixed(1))
  if (seconds < secondsPerMinute) return `${seconds.toFixed(1)} s`
  const wholeSeconds = Math.round(seconds)
  const minutes = Math.floor(wholeSeconds / secondsPerMinute)
  if (minutes < minutesPerHour) return `${minutes} min ${wholeSeconds % secondsPerMinute} s`
  return `${Math.floor(minutes / minutesPerHour)} h ${minutes % minutesPerHour} min`
}

const amount = String.raw`(\d+(?:\.\d+)?)\s*`
const typedDuration = new RegExp(
  String.raw`^(?:${amount}h(?:ours?|rs?)?)?\s*(?:${amount}m(?:inutes?|ins?)?)?\s*(?:${amount}s(?:econds?|ecs?)?)?$`,
  'i',
)

/**
 * Reads a duration that a user typed, such as "15 min", "1h30m" or "1.5 hours".
 * Returns undefined for other text, for a number without a unit and for parts
 * of a second.
 */
export function durationSeconds(text: string): number | undefined {
  const [match, hours = 0, minutes = 0, seconds = 0] = typedDuration.exec(text.trim()) ?? []
  if (!match) return undefined
  const total =
    (Number(hours) * minutesPerHour + Number(minutes)) * secondsPerMinute + Number(seconds)
  return Number.isInteger(total) ? total : undefined
}

/** Writes whole seconds the way `durationSeconds` reads them: "45 s", "15 min" or "1 h 30 min". */
export function editableDuration(totalSeconds: number): string {
  const totalMinutes = Math.floor(totalSeconds / secondsPerMinute)
  const parts = [
    { count: Math.floor(totalMinutes / minutesPerHour), unit: 'h' },
    { count: totalMinutes % minutesPerHour, unit: 'min' },
    { count: totalSeconds % secondsPerMinute, unit: 's' },
  ]
  return parts
    .filter(({ count }) => count > 0)
    .map(({ count, unit }) => `${count} ${unit}`)
    .join(' ')
}
