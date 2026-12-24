import type { LocationQuery, LocationQueryRaw } from 'vue-router'
import { explorerQuery, explorerViewOf } from './explorer-link'
import type { LineRange } from './explorer-link'

/** What the form of a new QA Finding starts with. */
export interface QaFindingDraft {
  code?: DraftedCode
  testRunId?: string
  /** Test Artifacts of the Test Run. */
  artifactIds?: string[]
}

export interface DraftedCode {
  repositoryId: string
  /** The full SHA. */
  commit: string
  /** The branch, tag or commit in which the user found it. The default branch when left out. */
  ref?: string
  path: string
  lines: LineRange
}

export function qaFindingsLink(projectId: string): string {
  return `/projects/${projectId}/qa-findings`
}

export function qaFindingLink(projectId: string, findingId: string): string {
  return `${qaFindingsLink(projectId)}/${findingId}`
}

/**
 * Links to the form of a new QA Finding, already filled in:
 *
 *     newQaFindingLink(project.id, { testRunId: run.id, artifactIds: [artifact.id] })
 */
export function newQaFindingLink(projectId: string, draft: QaFindingDraft = {}) {
  const { code, testRunId, artifactIds = [] } = draft
  const query: LocationQueryRaw & LocationQuery = {
    ...(code && {
      ...explorerQuery({ ref: code.commit, path: code.path, lines: code.lines }),
      repo: code.repositoryId,
      ...(code.ref && { from: code.ref }),
    }),
    ...(testRunId && { run: testRunId }),
    ...(artifactIds.length > 0 && { artifact: artifactIds }),
  }
  return { path: `${qaFindingsLink(projectId)}/new`, query }
}

/** Reads what `newQaFindingLink` wrote. Ignores what makes no sense. */
export function qaFindingDraftOf(query: LocationQuery): QaFindingDraft {
  const code = codeOf(query)
  const [testRunId] = textsOf(query.run)
  return {
    ...(code && { code }),
    ...(testRunId && { testRunId }),
    artifactIds: testRunId ? textsOf(query.artifact) : [],
  }
}

function codeOf(query: LocationQuery): DraftedCode | undefined {
  const [repositoryId] = textsOf(query.repo)
  const [ref] = textsOf(query.from)
  const view = explorerViewOf(query)
  if (!repositoryId || view.view !== 'files') return undefined
  const { ref: commit, path, lines } = view
  if (!commit || !path || !lines) return undefined
  return { repositoryId, commit, path, lines, ...(ref && { ref }) }
}

function textsOf(value: LocationQuery[string] | undefined): string[] {
  return [value].flat().filter((text): text is string => typeof text === 'string' && text !== '')
}
