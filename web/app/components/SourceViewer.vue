<script setup lang="ts">
import { defaultKeymap } from '@codemirror/commands'
import { search, searchKeymap } from '@codemirror/search'
import { RangeSet, StateEffect, StateField } from '@codemirror/state'
import type { EditorState } from '@codemirror/state'
import {
  Decoration,
  EditorView,
  GutterMarker,
  gutterLineClass,
  keymap,
  lineNumbers,
} from '@codemirror/view'

/**
 * Shows the text of one file with highlighting, line numbers and its own
 * search, because the browser's does not find lines out of sight. Fills the
 * height of its flex parent.
 *
 * `lines` are highlighted and scrolled to. The user selects them with a click
 * on a line number, Shift for a range, or with Enter in the text.
 */
const props = defineProps<{ content: string; path: string }>()
const lines = defineModel<LineRange>('lines')

const container = useTemplateRef('container')
const hintId = useId()

/** Where a range that Shift extends began. */
let anchor: number | undefined
let chosenLines: LineRange | undefined

const setHighlight = StateEffect.define<LineRange | undefined>()
const lineHighlight = Decoration.line({
  class: 'cm-linkedLine',
  attributes: { 'aria-current': 'location' },
})
const gutterHighlight = new (class extends GutterMarker {
  override elementClass = 'cm-linkedLine'
})()

/** Start positions of the highlighted lines that the file has. */
function positionsOf({ doc }: EditorState, range: LineRange | undefined): number[] {
  if (!range) return []
  const end = Math.min(range.end, doc.lines)
  const positions: number[] = []
  for (let number = range.start; number <= end; number++) positions.push(doc.line(number).from)
  return positions
}

const highlightedPositions = StateField.define<number[]>({
  create: (state) => positionsOf(state, lines.value),
  update(positions, { effects, state }) {
    const change = effects.find((effect) => effect.is(setHighlight))
    return change ? positionsOf(state, change.value) : positions
  },
  provide: (field) => [
    EditorView.decorations.from(field, (positions) =>
      RangeSet.of(positions.map((position) => lineHighlight.range(position))),
    ),
    gutterLineClass.from(field, (positions) =>
      RangeSet.of(positions.map((position) => gutterHighlight.range(position))),
    ),
  ],
})

function chooseLines(range: LineRange) {
  chosenLines = range
  lines.value = range
}

function handleLineNumberPress({ state }: EditorView, position: number, event: Event): boolean {
  if (!(event instanceof MouseEvent) || event.button !== 0) return false
  const { number } = state.doc.lineAt(position)
  const start = event.shiftKey ? (anchor ?? lines.value?.start ?? number) : number
  anchor = start
  chooseLines({ start: Math.min(start, number), end: Math.max(start, number) })
  // Keeps the browser from selecting text.
  event.preventDefault()
  return true
}

function chooseSelectedLines({ state }: EditorView): boolean {
  const { from, to } = state.selection.main
  const start = state.doc.lineAt(from).number
  anchor = start
  chooseLines({ start, end: state.doc.lineAt(to).number })
  return true
}

const theme = EditorView.theme({
  '&': { flex: '1', minWidth: '0', minHeight: '0' },
  '.cm-scroller': { overflow: 'auto' },
  '.cm-content': { padding: '0.5rem 0' },
  '.cm-lineNumbers .cm-gutterElement': { cursor: 'pointer' },
  '.cm-lineNumbers .cm-gutterElement:hover': { color: 'var(--ui-text-highlighted)' },
  '.cm-line.cm-linkedLine': {
    backgroundColor: 'color-mix(in oklab, var(--ui-warning) 18%, transparent)',
  },
  '.cm-gutterElement.cm-linkedLine': {
    backgroundColor: 'color-mix(in oklab, var(--ui-warning) 30%, var(--ui-bg))',
    color: 'var(--ui-text-highlighted)',
  },
  '.cm-panels': { backgroundColor: 'var(--ui-bg-elevated)', color: 'var(--ui-text)' },
  '.cm-panels-top': { borderBottom: '1px solid var(--ui-border)' },
  '.cm-textfield, .cm-button': {
    backgroundColor: 'var(--ui-bg)',
    backgroundImage: 'none',
    border: '1px solid var(--ui-border-accented)',
    borderRadius: 'var(--ui-radius)',
    color: 'var(--ui-text)',
  },
})

/** The lines as Git counts them: a line feed ends a line instead of starting one. */
const contentLines = computed(() => props.content.replace(/\r?\n$/, '').split(/\r?\n/))

const view = useCodeView(
  container,
  () => ({
    lines: contentLines.value,
    path: props.path,
    extensions: [
      lineNumbers({
        domEventHandlers: {
          mousedown: (pressedView, { from }, event) =>
            handleLineNumberPress(pressedView, from, event),
        },
      }),
      highlightedPositions,
      search({ top: true }),
      keymap.of([{ key: 'Enter', run: chooseSelectedLines }, ...searchKeymap, ...defaultKeymap]),
      EditorView.contentAttributes.of({
        'aria-label': `Source of ${props.path}`,
        'aria-describedby': hintId,
        // The text takes the focus, but needs no on-screen keyboard.
        inputmode: 'none',
      }),
      theme,
    ],
  }),
  (shownView) => {
    anchor = undefined
    scrollToLines(shownView)
  },
)

watch(lines, (range) => {
  if (!view.value) return
  view.value.dispatch({ effects: setHighlight.of(range) })
  // A click on a line that is in sight must not move the text.
  if (range?.start !== chosenLines?.start || range?.end !== chosenLines?.end) {
    scrollToLines(view.value)
  }
  chosenLines = undefined
})

function scrollToLines(shownView: EditorView) {
  const [first] = positionsOf(shownView.state, lines.value)
  if (first === undefined) return
  shownView.dispatch({ effects: EditorView.scrollIntoView(first, { y: 'center' }) })
}
</script>

<template>
  <div class="flex min-h-0 min-w-0 flex-1">
    <div ref="container" class="flex min-h-0 min-w-0 flex-1" />
    <p :id="hintId" class="sr-only">Press Enter to link to the selected lines.</p>
  </div>
</template>
