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

type QueryChanges = Record<string, string | string[] | undefined>

/**
 * Changes parameters of the address and goes back to the first page. The
 * address follows a moment later, so changes in quick succession build on
 * `latest` instead of undoing each other.
 */
export function queryChanger(
  shown: () => LocationQuery,
  replace: (query: LocationQuery) => Promise<unknown>,
) {
  let onItsWay: LocationQuery | undefined
  const latest = () => onItsWay ?? shown()

  async function change(changes: QueryChanges) {
    const { page: _firstPageAgain, ...kept } = latest()
    const wanted: LocationQuery = {}
    for (const [name, value] of Object.entries({ ...kept, ...changes })) {
      if (value !== undefined) wanted[name] = value
    }
    onItsWay = wanted
    try {
      await replace(wanted)
    } finally {
      if (onItsWay === wanted) onItsWay = undefined
    }
  }

  return { latest, change }
}
