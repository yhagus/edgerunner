import type { LocationQuery } from 'vue-router'
import { explorerQuery, explorerViewOf } from './explorer-link'
import type { ExplorerView } from './explorer-link'

/** What the QA Assets tab shows. `ref` is a commit SHA, and left out for the latest version. */
export type QaAssetView =
  | Exclude<ExplorerView, { view: 'compare' }>
  | { view: 'edit'; path: string }
  /** A form for a new file. `path` is the folder it starts in. */
  | { view: 'new'; path?: string }

/** The views that keep the file tree beside them. */
export type QaAssetFilesView = Extract<QaAssetView, { view?: 'files' | 'edit' | 'new' }>

/**
 * Links to the QA Assets of a Project, for `<NuxtLink :to>`:
 *
 *     qaAssetLink(project.id, { path: 'tests/api/cart.spec.ts' })
 *     qaAssetLink(project.id, { view: 'commit', commit: commitSha })
 */
export function qaAssetLink(
  projectId: string,
  target: QaAssetView,
): { path: string; query: Record<string, string> } {
  return { path: `/projects/${projectId}/qa-assets`, query: queryOf(target) }
}

function queryOf(target: QaAssetView): Record<string, string> {
  if (target.view !== 'edit' && target.view !== 'new') return explorerQuery(target)
  return { view: target.view, ...(target.path && { path: target.path }) }
}

/** Reads the view from the query of a link. Ignores what makes no sense. */
export function qaAssetViewOf(query: LocationQuery): QaAssetView {
  const view = explorerViewOf(query)
  const { path, ref } = view
  if (query.view === 'edit' && path) return { view: 'edit', path }
  if (query.view === 'new') return { view: 'new', ...(path && { path }) }
  // The history is a single line, so there is nothing to compare.
  if (view.view === 'compare') {
    return { view: 'files', ...(ref && { ref }), ...(path && { path }) }
  }
  return view
}
