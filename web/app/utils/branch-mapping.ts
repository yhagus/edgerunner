import type { Schemas } from '~/api/api-client'

export type BranchMapping = Schemas['BranchMappingView']

/** Whether a branch was chosen, so that the default branch does not count. */
export function isMapped({ source }: Pick<BranchMapping, 'source'>): boolean {
  return source === 'mapping'
}

/** Refs to use instead of the mapped branches, by the ID of their Tracked Repository. */
export type BranchOverrides = Record<string, string>

/** Leaves out overrides of Tracked Repositories that are no longer in the Project. */
export function overridesOf(
  mappings: Pick<BranchMapping, 'repositoryId'>[],
  overrides: BranchOverrides,
): BranchOverrides {
  const known = new Set(mappings.map(({ repositoryId }) => repositoryId))
  return Object.fromEntries(Object.entries(overrides).filter(([id]) => known.has(id)))
}
