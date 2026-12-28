import type { LocationQuery } from 'vue-router'
import type { Schemas } from '~/api/api-client'

export type UsageGroup = Schemas['UsageGroup']
export type UsageTotals = Schemas['UsageTotals']

/** What the usage can be added up by, from the widest to the narrowest. */
export const usageGroupings = {
  project: { label: 'Project', noun: 'Project' },
  user: { label: 'User', noun: 'user' },
  chat_thread: { label: 'Chat Thread', noun: 'Chat Thread' },
} as const

export type UsageGrouping = keyof typeof usageGroupings

export function isUsageGrouping(value: unknown): value is UsageGrouping {
  return typeof value === 'string' && value in usageGroupings
}

const daysOfPeriod = { '7d': 7, '30d': 30, '90d': 90 } as const

export const usagePeriods = {
  '7d': 'Last 7 days',
  '30d': 'Last 30 days',
  '90d': 'Last 90 days',
  all: 'All time',
} as const

export type UsagePreset = keyof typeof usagePeriods

/** Days are written like 2026-12-24, in the time zone of the browser. Both count. */
export type UsagePeriod =
  | { preset: UsagePreset }
  | { preset?: undefined; firstDay: string; lastDay: string }

const defaultPreset = '30d'

/** Reads the period from the query of the page. Ignores what makes no sense. */
export function usagePeriodOf({ period, from, to }: LocationQuery): UsagePeriod {
  if (isDay(from) && isDay(to) && from <= to) return { firstDay: from, lastDay: to }
  return { preset: isUsagePreset(period) ? period : defaultPreset }
}

export function isUsagePreset(value: unknown): value is UsagePreset {
  return typeof value === 'string' && value in usagePeriods
}

function isDay(value: unknown): value is string {
  return (
    typeof value === 'string' &&
    /^\d{4}-\d{2}-\d{2}$/.test(value) &&
    !Number.isNaN(startOfDay(value).getTime())
  )
}

/** The moments that bound a period for the API, which leaves out `to` itself. */
export function usageTimeRange(period: UsagePeriod, now: Date): { from?: string; to?: string } {
  const { preset } = period
  if (preset === undefined) {
    const from = startOfDay(period.firstDay)
    const to = daysAfter(startOfDay(period.lastDay), 1)
    return { from: from.toISOString(), to: to.toISOString() }
  }
  if (preset === 'all') return {}
  return { from: daysAfter(now, 1 - daysOfPeriod[preset]).toISOString() }
}

/** The first and last day of a period, for a user who wants to change them. */
export function usageDays(period: UsagePeriod, now: Date): { firstDay: string; lastDay: string } {
  const { preset } = period
  if (preset === undefined) return period
  const days = daysOfPeriod[preset === 'all' ? defaultPreset : preset]
  return { firstDay: dayText(daysAfter(now, 1 - days)), lastDay: dayText(now) }
}

function startOfDay(day: string): Date {
  return new Date(`${day}T00:00`)
}

/** Midnight, some days away. Not every day has 24 hours. */
function daysAfter(date: Date, days: number): Date {
  return new Date(date.getFullYear(), date.getMonth(), date.getDate() + days)
}

function dayText(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, '0')
  return `${date.getFullYear()}-${month}-${String(date.getDate()).padStart(2, '0')}`
}

/** Names a group also when it was deleted, or when the user may not read its name. */
export function usageGroupName(
  grouping: UsageGrouping,
  { id, name, deleted }: Pick<UsageGroup, 'id' | 'name' | 'deleted'>,
): string {
  if (name) return name
  if (!id) {
    // The API adds up the threads of others with those that were deleted.
    return grouping === 'chat_thread'
      ? 'Other Chat Threads'
      : 'Users deleted before their turns started'
  }
  const { label, noun } = usageGroupings[grouping]
  const shortId = id.slice(-8)
  return deleted ? `Deleted ${noun} ${shortId}` : `${label} ${shortId}`
}

const number = new Intl.NumberFormat('en')

export function numberText(value: number): string {
  return number.format(value)
}

/** Words a count of turns, such as "1 turn" or "1,200 turns". */
export function turnsText(turns: number): string {
  return `${numberText(turns)} ${turns === 1 ? 'turn' : 'turns'}`
}

const dollars = new Intl.NumberFormat('en', { style: 'currency', currency: 'USD' })
const smallestShownCost = 0.01

/** Words an estimated cost. Null means that nobody knows it, which is not the same as nothing. */
export function costText(cost: Schemas['UsageCost'] | null): string {
  if (!cost) return 'Unknown'
  if (cost.usd > 0 && cost.usd < smallestShownCost) {
    return `under ${dollars.format(smallestShownCost)}`
  }
  return dollars.format(cost.usd)
}

/** Whether no turn reported its tokens, so that their sum of zero says nothing. */
export function hasUnknownTokens({ turns, unreportedTurns }: UsageTotals): boolean {
  return turns > 0 && unreportedTurns === turns
}

type TokenKind =
  | 'inputTokens'
  | 'outputTokens'
  | 'cacheCreationTokens'
  | 'cacheReadTokens'
  | 'totalTokens'

export function tokensText(totals: UsageTotals, kind: TokenKind): string {
  return hasUnknownTokens(totals) ? 'Unknown' : numberText(totals[kind])
}
