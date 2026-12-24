import { describe, expect, it } from 'vitest'
import { splitDiffText, unifiedDiffText } from '~/utils/diff-text'
import type { DiffText } from '~/utils/diff-text'

function line(kind: string, oldNumber: number, newNumber: number, text: string) {
  return { kind, oldNumber, newNumber, text, noNewline: false }
}

/** Two lines replaced by three, and one line removed further down. */
const hunks = [
  {
    oldStart: 1,
    oldLines: 4,
    newStart: 1,
    newLines: 5,
    lines: [
      line('context', 1, 1, 'import a'),
      line('deleted', 2, 0, 'old one'),
      line('deleted', 3, 0, 'old two'),
      line('added', 0, 2, 'new one'),
      line('added', 0, 3, 'new two'),
      line('added', 0, 4, 'new three'),
      line('context', 4, 5, 'run()'),
    ],
  },
  {
    oldStart: 20,
    oldLines: 2,
    newStart: 21,
    newLines: 1,
    lines: [line('deleted', 20, 0, 'gone'), line('context', 21, 21, 'end')],
  },
]

/** One row per line, such as "2 - old one", with "" for a gap. */
function rows({ lines }: DiffText): string[] {
  const signs = { context: ' ', added: '+', deleted: '-', gap: '' }
  return lines.map(({ kind, oldNumber, newNumber, text }) =>
    kind === 'gap' ? '' : `${oldNumber || newNumber} ${signs[kind]} ${text}`,
  )
}

describe('unifiedDiffText', () => {
  it('keeps the order of the diff and marks where each hunk starts', () => {
    const text = unifiedDiffText(hunks)

    expect(text.lines.map((entry) => entry.text)).toEqual([
      'import a',
      'old one',
      'old two',
      'new one',
      'new two',
      'new three',
      'run()',
      'gone',
      'end',
    ])
    expect(text.hunks).toEqual([
      { firstLine: 0, header: '@@ -1,4 +1,5 @@' },
      { firstLine: 7, header: '@@ -20,2 +21,1 @@' },
    ])
  })

  it('drops the carriage returns of a file that ends every line with one', () => {
    const lines = [line('deleted', 1, 0, 'a\r'), line('added', 0, 1, 'b\r')]
    const text = unifiedDiffText([{ oldStart: 1, oldLines: 1, newStart: 1, newLines: 1, lines }])

    expect(text.lines.map((entry) => entry.text)).toEqual(['a', 'b'])
  })

  it('keeps them when the line endings are what changed', () => {
    const lines = [line('deleted', 1, 0, 'a\r'), line('added', 0, 1, 'a')]
    const text = unifiedDiffText([{ oldStart: 1, oldLines: 1, newStart: 1, newLines: 1, lines }])

    expect(text.lines.map((entry) => entry.text)).toEqual(['a\r', 'a'])
  })
})

describe('splitDiffText', () => {
  it('puts replaced lines side by side and fills the shorter side', () => {
    const { before, after } = splitDiffText(hunks)

    expect(rows(before)).toEqual([
      '1   import a',
      '2 - old one',
      '3 - old two',
      '',
      '4   run()',
      '20 - gone',
      '21   end',
    ])
    expect(rows(after)).toEqual([
      '1   import a',
      '2 + new one',
      '3 + new two',
      '4 + new three',
      '4   run()',
      '',
      '21   end',
    ])
    expect(before.hunks.map(({ firstLine }) => firstLine)).toEqual([0, 5])
    expect(after.hunks).toEqual(before.hunks)
  })

  it('does not pair a deletion with an addition above it', () => {
    const lines = [line('added', 0, 1, 'first'), line('deleted', 1, 0, 'last')]
    const hunk = { oldStart: 1, oldLines: 1, newStart: 1, newLines: 1, lines }
    const { before, after } = splitDiffText([hunk])

    expect(rows(before)).toEqual(['', '1 - last'])
    expect(rows(after)).toEqual(['1 + first', ''])
  })
})
