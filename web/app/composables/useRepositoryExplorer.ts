import { useExplorerNavigation } from '~/composables/useExplorerNavigation'
import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { apiErrorOf } from '~/api/api-error'

export type GitTree = Schemas['GetTreeResponse']
export type GitFile = Schemas['GetFileResponse']
export type GitCommit = Schemas['GitCommit']

export type PathContent =
  | { kind: 'directory'; tree: GitTree }
  | { kind: 'file'; file: GitFile }
  /** Another repository at a fixed commit. Its code is not in this one. */
  | { kind: 'submodule' }

const commitsPerPage = 50

/**
 * Reads and links to one Tracked Repository of the open Project. A `ref` is a
 * branch, tag or commit SHA, and empty for the default branch.
 */
export function useRepositoryExplorer(repositoryId: string) {
  const api = useApi()
  const { link } = useExplorerNavigation()
  const projectId = useProject().value.id
  const path = { projectId, id: repositoryId }
  const base = '/api/v1/projects/{projectId}/tracked-repositories/{id}'

  type PathQuery = { ref?: string; path?: string }

  function readTree(query: PathQuery): Promise<GitTree> {
    return unwrap(api.GET(`${base}/tree`, { params: { path, query } }))
  }

  /** Reads whatever is at a path. */
  async function readPath(query: PathQuery): Promise<PathContent> {
    try {
      const file = await unwrap(api.GET(`${base}/file`, { params: { path, query } }))
      return { kind: 'file', file }
    } catch (error) {
      if (apiErrorOf(error)?.code !== 'GIT_PATH_NOT_FILE') throw error
    }
    try {
      return { kind: 'directory', tree: await readTree(query) }
    } catch (error) {
      if (apiErrorOf(error)?.code !== 'GIT_PATH_NOT_DIRECTORY') throw error
      return { kind: 'submodule' }
    }
  }

  /** Whether the repository still has a ref. It can lose commits when a branch is deleted. */
  async function hasRef(ref: string): Promise<boolean> {
    try {
      const query = { ref, limit: 1 }
      await unwrap(api.GET(`${base}/commits`, { params: { path, query } }))
      return true
    } catch (error) {
      if (apiErrorOf(error)?.code === 'GIT_REF_NOT_FOUND') return false
      throw error
    }
  }

  function listBranches(search?: string) {
    return unwrap(api.GET(`${base}/branches`, { params: { path, query: { search } } }))
  }

  /** The name of the branch that a ref means, or nothing for a tag or commit. */
  async function branchOf(ref: string): Promise<string | undefined> {
    if (isCommitSha(ref) || ref.startsWith('refs/tags/')) return undefined
    const { items } = await listBranches(ref)
    return items.find(({ name }) => name === ref)?.name
  }

  return {
    readRepository: () => unwrap(api.GET(base, { params: { path } })),
    readTree,
    readPath,
    hasRef,
    branchOf,
    linkTo: (view: ExplorerView) => link(projectId, repositoryId, view),
    permalink: (view: ExplorerView) => explorerLink(projectId, repositoryId, view),
    listBranches,
    listTags: (search?: string) =>
      unwrap(api.GET(`${base}/tags`, { params: { path, query: { search } } })),
    listCommits: (query: PathQuery & { pageToken?: string }) =>
      unwrap(
        api.GET(`${base}/commits`, {
          params: { path, query: { limit: commitsPerPage, ...query } },
        }),
      ),
    readCommitDiff: (query: PathQuery) =>
      unwrap(api.GET(`${base}/commit-diff`, { params: { path, query } })),
    compareRefs: (query: { base?: string; head?: string; path?: string }) =>
      unwrap(api.GET(`${base}/compare`, { params: { path, query } })),
  }
}
