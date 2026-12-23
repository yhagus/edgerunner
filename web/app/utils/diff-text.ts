import type { Schemas } from '~/api/api-client'

export type GitDiff = Schemas['GitDiff']
export type GitFileDiff = Schemas['GitFileDiff']
type GitHunk = Schemas['GitHunk']

export interface DiffTextLine {
  /** A gap keeps both sides of a split diff aligned. */
  kind: 'context' | 'added' | 'deleted' | 'gap'
  /** 0 when the line is not on that side. */
  oldNumber: number
  newNumber: number
  text: string
  /** The file ends here without a line feed. */
  noNewline: boolean
}

/** The hunks of a file as one text, with what to show about its lines. */
export interface DiffText {
  lines: DiffTextLine[]
  hunks: {
    /** Index in `lines`. */
    firstLine: number
    header: string
  }[]
}

const gap: DiffTextLine = { kind: 'gap', oldNumber: 0, newNumber: 0, text: '', noNewline: false }

/** Deleted and added lines below each other, in the order of the diff. */
export function unifiedDiffText(hunks: GitHunk[]): DiffText {
  const text: DiffText = { lines: [], hunks: [] }
  for (const hunk of withoutCarriageReturns(hunks)) {
    text.hunks.push({ firstLine: text.lines.length, header: headerOf(hunk) })
    text.lines.push(...hunk.lines.map(diffTextLine))
  }
  return text
}

/** The old and the new text, with gaps so that line n is beside line n. */
export function splitDiffText(hunks: GitHunk[]): { before: DiffText; after: DiffText } {
  const before: DiffText = { lines: [], hunks: [] }
  const after: DiffText = { lines: [], hunks: [] }

  function align() {
    const length = Math.max(before.lines.length, after.lines.length)
    for (const { lines } of [before, after]) while (lines.length < length) lines.push(gap)
  }

  for (const hunk of withoutCarriageReturns(hunks)) {
    align()
    const start = { firstLine: before.lines.length, header: headerOf(hunk) }
    before.hunks.push(start)
    after.hunks.push(start)

    let previousKind: DiffTextLine['kind'] = 'context'
    for (const line of hunk.lines.map(diffTextLine)) {
      // A deletion after an addition belongs to the next change.
      if (line.kind === 'context' || (line.kind === 'deleted' && previousKind === 'added')) align()
      if (line.kind !== 'added') before.lines.push(line)
      if (line.kind !== 'deleted') after.lines.push(line)
      previousKind = line.kind
    }
  }
  align()
  return { before, after }
}

function diffTextLine(line: Schemas['GitDiffLine']): DiffTextLine {
  return { ...line, kind: kindOf(line.kind) }
}

function kindOf(kind: string): DiffTextLine['kind'] {
  return kind === 'added' || kind === 'deleted' ? kind : 'context'
}

function headerOf({ oldStart, oldLines, newStart, newLines }: GitHunk): string {
  return `@@ -${oldStart},${oldLines} +${newStart},${newLines} @@`
}

/** They are noise in a file with Windows line endings, but not in a file that mixes both. */
function withoutCarriageReturns(hunks: GitHunk[]): GitHunk[] {
  const hasWindowsLineEndings = hunks.every(({ lines }) =>
    lines.every(({ text, noNewline }) => noNewline || text.endsWith('\r')),
  )
  if (!hasWindowsLineEndings) return hunks
  return hunks.map((hunk) => ({
    ...hunk,
    lines: hunk.lines.map((line) => ({ ...line, text: line.text.replace(/\r$/, '') })),
  }))
}
