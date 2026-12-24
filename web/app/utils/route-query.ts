import type { LocationQuery } from 'vue-router'

type QueryValue = LocationQuery[string] | undefined

/** All texts of a parameter in the address. */
export function queryTexts(value: QueryValue): string[] {
  return [value].flat().filter((text): text is string => typeof text === 'string' && text !== '')
}

/** The first text of a parameter in the address, if there is any. */
export function queryText(value: QueryValue): string | undefined {
  return queryTexts(value)[0]
}

/** The page of a list, counted from 1. Anything else means the first one. */
export function queryPage(query: LocationQuery): number {
  return Math.max(1, Math.trunc(Number(queryText(query.page))) || 1)
}
