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
