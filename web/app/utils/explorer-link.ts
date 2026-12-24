import type { LocationQuery } from 'vue-router'

/** Lines of a file, counted from 1. Both ends belong to it. */
export interface LineRange {
  start: number
  end: number
}

/** A branch, tag or commit SHA. The default branch when left out. */
type Ref = string

/** What the Repository Explorer shows of a Tracked Repository. */
export type ExplorerView =
  | { view?: 'files'; ref?: Ref; path?: string; lines?: LineRange }
  /** History, with a path only of that file or directory. */
  | { view: 'commits'; ref?: Ref; path?: string }
  /** What one commit changed. `ref` is where the user came from. */
  | { view: 'commit'; commit: string; ref?: Ref; path?: string }
  /** What `ref` changed since it diverged from `base`. */
  | { view: 'compare'; base?: Ref; ref?: Ref; path?: string }

/**
 * Links to the Repository Explorer of a Project, for `<NuxtLink :to>`:
 *
 *     explorerLink(project.id, repository.id, {
 *       ref: commitSha,
 *       path: 'src/cart.ts',
 *       lines: { start: 12, end: 18 },
 *     })
 *
 * Name a commit SHA as the ref when the link must keep showing the same code.
 */
export function explorerLink(
  projectId: string,
  repositoryId: string,
  target: ExplorerView,
): { path: string; query: Record<string, string> } {
  const query = { repo: repositoryId, ...explorerQuery(target) }
  return { path: `/projects/${projectId}/explorer`, query }
}

/** The part of a link that names the view. `explorerViewOf` reads it back. */
export function explorerQuery(target: ExplorerView): Record<string, string> {
  const { view = 'files', ref, path } = target
  const query: Record<string, string> = {}
  if (view !== 'files') query.view = view
  if (target.view === 'commit') query.commit = target.commit
  if (target.view === 'compare' && target.base) query.base = target.base
  if (ref) query.ref = ref
  if (path) query.path = path
  if ('lines' in target && target.lines) query.line = formatLines(target.lines)
  return query
}

/** Reads the view from the query of a link. Ignores what makes no sense. */
export function explorerViewOf(query: LocationQuery): ExplorerView {
  const ref = textOf(query.ref)
  const path = textOf(query.path)?.replace(/^\/+|\/+$/g, '')
  const common = { ...(ref && { ref }), ...(path && { path }) }
  const commit = textOf(query.commit)
  const base = textOf(query.base)
  const lines = linesOf(textOf(query.line))

  if (query.view === 'commits') return { view: 'commits', ...common }
  if (query.view === 'commit' && commit) return { view: 'commit', commit, ...common }
  if (query.view === 'compare') return { view: 'compare', ...(base && { base }), ...common }
  return { view: 'files', ...common, ...(path && lines && { lines }) }
}

function textOf(value: LocationQuery[string] | undefined): string | undefined {
  const text = Array.isArray(value) ? value[0] : value
  return text || undefined
}

function formatLines({ start, end }: LineRange): string {
  return start === end ? String(start) : `${start}-${end}`
}

function linesOf(text = ''): LineRange | undefined {
  const [, first, last = first] = /^([1-9]\d{0,8})(?:-([1-9]\d{0,8}))?$/.exec(text) ?? []
  if (!first || !last) return undefined
  const numbers = [Number(first), Number(last)]
  return { start: Math.min(...numbers), end: Math.max(...numbers) }
}
