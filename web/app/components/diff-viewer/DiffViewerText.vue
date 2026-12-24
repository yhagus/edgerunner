<script setup lang="ts">
import { RangeSet } from '@codemirror/state'
import type { Range } from '@codemirror/state'
import { Decoration, EditorView, GutterMarker, WidgetType, gutter } from '@codemirror/view'

/** One column of a file's diff: both sides below each other, or one of them. */
const props = defineProps<{
  label: string
  path: string
  text: DiffText
  /** Which line numbers to show. */
  numbers: readonly ('oldNumber' | 'newNumber')[]
}>()

const container = useTemplateRef('container')

class TextWidget extends WidgetType {
  constructor(
    readonly className: string,
    readonly text: string,
    /** What a screen reader says instead of a sign. */
    readonly meaning?: string,
  ) {
    super()
  }

  override eq(other: TextWidget) {
    return other.className === this.className && other.text === this.text
  }

  override toDOM() {
    const element = document.createElement(this.className === 'cm-hunk' ? 'div' : 'span')
    element.className = this.className
    element.textContent = this.text
    if (this.meaning) {
      element.setAttribute('role', 'img')
      element.setAttribute('aria-label', this.meaning)
    }
    return element
  }
}

class NumberMarker extends GutterMarker {
  constructor(readonly number: number) {
    super()
  }

  override eq(other: NumberMarker) {
    return other.number === this.number
  }

  override toDOM() {
    return document.createTextNode(String(this.number))
  }
}

const signs = {
  context: new TextWidget('cm-sign', ' '),
  added: new TextWidget('cm-sign', '+', 'Added'),
  deleted: new TextWidget('cm-sign', '−', 'Deleted'),
  gap: new TextWidget('cm-sign', ' '),
}
const noNewline = new TextWidget('cm-noNewline', 'No newline at end of file')

/** Colors of the lines, their signs and the hunk headers. */
function decorationsOf({ lines, hunks }: DiffText) {
  const headers = new Map(hunks.map(({ firstLine, header }) => [firstLine, header]))
  const ranges: Range<Decoration>[] = []
  let position = 0
  for (const [index, line] of lines.entries()) {
    const header = headers.get(index)
    if (header) {
      const widget = new TextWidget('cm-hunk', header)
      ranges.push(Decoration.widget({ widget, block: true, side: -1 }).range(position))
    }
    ranges.push(
      Decoration.line({ class: `cm-diff-${line.kind}` }).range(position),
      Decoration.widget({ widget: signs[line.kind], side: -1 }).range(position),
    )
    const end = position + line.text.length
    if (line.noNewline) ranges.push(Decoration.widget({ widget: noNewline, side: 1 }).range(end))
    position = end + 1
  }
  return RangeSet.of(ranges, true)
}

function numberGutter(side: 'oldNumber' | 'newNumber') {
  const { lines } = props.text
  const highest = lines.reduce((number, line) => Math.max(number, line[side]), 0)
  return gutter({
    class: 'cm-lineNumbers',
    lineMarker(view, { from }) {
      const number = lines[view.state.doc.lineAt(from).number - 1]?.[side]
      return number ? new NumberMarker(number) : null
    },
    initialSpacer: () => new NumberMarker(highest),
  })
}

/** Tints that let the highlighting show through in both themes. */
const added = 'color-mix(in oklab, var(--ui-success) 14%, transparent)'
const deleted = 'color-mix(in oklab, var(--ui-error) 14%, transparent)'

const theme = EditorView.theme({
  '&': { minWidth: '0' },
  '.cm-scroller': { overflowX: 'auto' },
  '.cm-line': { paddingInlineStart: '0.25rem' },
  '.cm-lineNumbers .cm-gutterElement': { textAlign: 'end' },
  '.cm-sign': {
    display: 'inline-block',
    width: '1.25rem',
    color: 'var(--ui-text-highlighted)',
    userSelect: 'none',
  },
  '.cm-diff-added': { backgroundColor: added },
  '.cm-diff-deleted': { backgroundColor: deleted },
  '.cm-diff-gap': { backgroundColor: 'var(--ui-bg-elevated)' },
  '.cm-hunk': {
    padding: '0 0.75rem',
    backgroundColor: 'var(--ui-bg-muted)',
    color: 'var(--ui-text-muted)',
    userSelect: 'none',
  },
  '.cm-noNewline': {
    marginInlineStart: '1rem',
    color: 'var(--ui-text-muted)',
    fontStyle: 'italic',
    userSelect: 'none',
  },
})

useCodeView(container, () => ({
  lines: props.text.lines.map(({ text }) => text),
  path: props.path,
  extensions: [
    props.numbers.map(numberGutter),
    EditorView.decorations.of(decorationsOf(props.text)),
    EditorView.editable.of(false),
    // Focusable, to scroll long lines with the keyboard.
    EditorView.contentAttributes.of({ 'aria-label': props.label, tabindex: '0' }),
    theme,
  ],
}))
</script>

<template>
  <div ref="container" class="min-w-0" />
</template>
