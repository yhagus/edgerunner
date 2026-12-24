import type { Schemas } from '~/api/api-client'

export type BranchMapping = Schemas['BranchMappingView']

/** Whether a branch was chosen, so that the default branch does not count. */
export function isMapped({ source }: Pick<BranchMapping, 'source'>): boolean {
  return source === 'mapping'
}
