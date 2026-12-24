import type { Schemas } from '~/api/api-client'
import { unwrap } from '~/api/api-client'
import { apiErrorOf } from '~/api/api-error'

export type QaAssetContent = Extract<PathContent, { kind: 'directory' | 'file' }>

const commitsPerPage = 50

/**
 * Reads, changes and links to the QA Assets of the open Project. A `ref` is a
 * commit SHA, and left out for the latest version.
 */
export function useQaAssets() {
  const api = useApi()
  const projectId = useProject().value.id
  const path = { projectId }
  const base = '/api/v1/projects/{projectId}/qa-assets'

  type PathQuery = { ref?: string; path?: string }

  function readTree(query: PathQuery): Promise<GitTree> {
    return unwrap(api.GET(`${base}/tree`, { params: { path, query } }))
  }

  function readFile(query: PathQuery): Promise<GitFile> {
    return unwrap(api.GET(`${base}/file`, { params: { path, query } }))
  }

  /** Reads whatever is at a path. Without one, that is the root folder. */
  async function readPath(query: PathQuery): Promise<QaAssetContent> {
    if (query.path) {
      try {
        return { kind: 'file', file: await readFile(query) }
      } catch (error) {
        if (apiErrorOf(error)?.code !== 'GIT_PATH_NOT_FILE') throw error
      }
    }
    return { kind: 'directory', tree: await readTree(query) }
  }

  return {
    projectId,
    linkTo: (view: QaAssetView) => qaAssetLink(projectId, view),
    readTree,
    readFile,
    readPath,
    createFile: (body: Schemas['QaAssetServiceCreateQaAssetBody']) =>
      unwrap(api.POST(`${base}/file`, { params: { path }, body })),
    updateFile: (body: Schemas['QaAssetServiceUpdateQaAssetBody']) =>
      unwrap(api.PUT(`${base}/file`, { params: { path }, body })),
    deleteFile: (query: { path: string; version: string }) =>
      unwrap(api.DELETE(`${base}/file`, { params: { path, query } })),
    listCommits: (query: { path?: string; pageToken?: string }) =>
      unwrap(
        api.GET(`${base}/commits`, {
          params: { path, query: { limit: commitsPerPage, ...query } },
        }),
      ),
    readCommitDiff: (commitSha: string, filePath?: string) =>
      unwrap(
        api.GET(`${base}/commits/{commitSha}`, {
          params: { path: { projectId, commitSha }, query: { path: filePath } },
        }),
      ),
    revertCommit: (commitSha: string) =>
      unwrap(
        api.POST(`${base}/commits/{commitSha}/revert`, {
          params: { path: { projectId, commitSha } },
          body: {},
        }),
      ),
  }
}
