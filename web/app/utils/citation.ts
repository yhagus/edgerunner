import type { Schemas } from '~/api/api-client'
import type { LineRange } from './explorer-link'

/** A Tracked Repository as the agent saw it in one turn. */
export type CitedRepository = Pick<
  Schemas['ChatTurnRepository'],
  'repositoryId' | 'folder' | 'commit'
>

/** Lines of code that the agent refers to. */
export interface Citation {
  repositoryId: string
  commit: string
  path: string
  lines: LineRange
}

/** `<folder>/<path>:<line>` or `<folder>/<path>:<first>-<last>`, see internal/runner/claude.go. */
const citationInText =
  /(?<![\w./@-])(?<folder>\w[\w.-]*)\/(?<path>[^\s:`]+):(?<first>\d{1,9})(?:-(?<last>\d{1,9}))?/g
const citationAtStart = new RegExp(`^${citationInText.source}`)
/** Set apart from other text, a path can have spaces. */
const citationAlone =
  /^(?<folder>\w[\w.-]*)\/(?<path>[^:\n]+):(?<first>\d{1,9})(?:-(?<last>\d{1,9}))?$/

/** Finds the first citation in a text. A folder that the turn did not have makes none. */
export function findCitation(
  text: string,
  repositories: readonly CitedRepository[],
): { index: number; text: string; citation: Citation } | undefined {
  for (const match of text.matchAll(citationInText)) {
    const citation = citationOf(match, repositories)
    if (citation) return { index: match.index, text: match[0], citation }
  }
  return undefined
}

/** Reads the citation that a text starts with. */
export function citationAtStartOf(
  text: string,
  repositories: readonly CitedRepository[],
): { text: string; citation: Citation } | undefined {
  const match = citationAtStart.exec(text)
  const citation = match && citationOf(match, repositories)
  return citation ? { text: match[0], citation } : undefined
}

/** Reads a text that is a citation as a whole. */
export function readCitation(
  text: string,
  repositories: readonly CitedRepository[],
): Citation | undefined {
  const match = citationAlone.exec(text)
  return match ? citationOf(match, repositories) : undefined
}

function citationOf(
  { groups = {} }: RegExpExecArray | RegExpMatchArray,
  repositories: readonly CitedRepository[],
): Citation | undefined {
  const { folder, path, first, last = first } = groups
  const repository = repositories.find((candidate) => candidate.folder === folder)
  if (!repository || !path) return undefined
  const { repositoryId, commit } = repository
  const lines = [Number(first), Number(last)]
  return {
    repositoryId,
    commit,
    path,
    lines: { start: Math.min(...lines), end: Math.max(...lines) },
  }
}
