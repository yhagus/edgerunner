import type { LocationQuery } from 'vue-router'
import { queryText } from './route-query'

const projectScopes = ['accessible', 'owned', 'shared', 'all'] as const

/** Which Projects a list holds, as the API names it. Only administrators may use `all`. */
export type ProjectScope = (typeof projectScopes)[number]

/** The scope in the address. Anything else means the everyday list. */
export function projectScopeOf(query: LocationQuery): ProjectScope {
  return projectScopes.find((scope) => scope === queryText(query.scope)) ?? 'accessible'
}
