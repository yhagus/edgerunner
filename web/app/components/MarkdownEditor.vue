<script setup lang="ts">
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
import { yamlFrontmatter } from '@codemirror/lang-yaml'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { EditorState } from '@codemirror/state'
import { EditorView, keymap, placeholder as placeholderText } from '@codemirror/view'
import { tags } from '@lezer/highlight'

/**
 * Edits Markdown as plain text with highlighting, including YAML frontmatter.
 * Fills the height that its flex parent leaves.
 */
const props = defineProps<{
  label: string
  /** Limit of the API, which counts UTF-8 bytes. */
  maxBytes: number
  placeholder?: string
  /** Why the API refused the text. */
  error?: string
  readonly?: boolean
}>()
const text = defineModel<string>({ required: true })

defineSlots<{ help?(): unknown }>()

const bytesPerKilobyte = 1024

const container = useTemplateRef('container')
const hintId = useId()
let view: EditorView | undefined

const size = computed(() => new TextEncoder().encode(text.value).length)
const isTooLong = computed(() => size.value > props.maxBytes)
const sizeLabel = computed(() => {
  const used = (size.value / bytesPerKilobyte).toFixed(1)
  return `${used} of ${props.maxBytes / bytesPerKilobyte} KB`
})

/** Moves a theme color towards the text color, for enough contrast in both themes. */
function readable(color: string) {
  return `color-mix(in oklab, var(${color}) 65%, var(--ui-text-highlighted))`
}

// The variables of Nuxt UI follow the light and dark theme on their own.
const theme = EditorView.theme({
  '&': { flex: '1', minHeight: '0', backgroundColor: 'transparent', color: 'var(--ui-text)' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { overflow: 'auto', fontFamily: 'var(--font-mono)', lineHeight: '1.6' },
  '.cm-content': { padding: '0.75rem 0', caretColor: 'var(--ui-text-highlighted)' },
  '.cm-line': { padding: '0 0.75rem' },
  '.cm-placeholder': { color: 'var(--ui-text-muted)' },
})
const highlighting = HighlightStyle.define([
  { tag: tags.heading, color: 'var(--ui-text-highlighted)', fontWeight: '600' },
  { tag: tags.strong, color: 'var(--ui-text-highlighted)', fontWeight: '600' },
  { tag: tags.emphasis, fontStyle: 'italic' },
  { tag: tags.strikethrough, textDecoration: 'line-through' },
  {
    tag: [tags.link, tags.url, tags.definition(tags.propertyName)],
    color: readable('--ui-primary'),
  },
  { tag: tags.monospace, color: readable('--ui-success') },
  { tag: [tags.processingInstruction, tags.meta, tags.comment], color: 'var(--ui-text-muted)' },
])

onMounted(() => {
  view = new EditorView({
    parent: container.value ?? undefined,
    doc: text.value,
    extensions: [
      // Tab is left alone, so that it still moves the focus.
      keymap.of([...defaultKeymap, ...historyKeymap]),
      history(),
      yamlFrontmatter({ content: markdown({ base: markdownLanguage }) }),
      syntaxHighlighting(highlighting),
      theme,
      EditorView.lineWrapping,
      EditorState.readOnly.of(props.readonly),
      placeholderText(props.placeholder ?? ''),
      EditorView.contentAttributes.of({
        'aria-label': props.label,
        'aria-describedby': hintId,
        spellcheck: 'true',
      }),
      EditorView.updateListener.of((update) => {
        if (update.docChanged) text.value = update.state.doc.toString()
      }),
    ],
  })
})
onBeforeUnmount(() => view?.destroy())

watch(text, (value) => {
  if (!view || value === view.state.doc.toString()) return
  view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } })
})
</script>

<template>
  <div class="flex min-h-80 flex-1 flex-col gap-1.5">
    <div
      ref="container"
      class="flex min-h-0 flex-1 overflow-hidden rounded-md bg-default text-sm ring ring-inset focus-within:ring-2"
      :class="error || isTooLong ? 'ring-error' : 'ring-accented focus-within:ring-primary'"
    />
    <div :id="hintId" class="flex items-start justify-between gap-4 text-sm text-muted">
      <p v-if="error" role="alert" class="text-error">{{ error }}</p>
      <p v-else-if="isTooLong" class="text-error">Too long to save. Shorten the text.</p>
      <div v-else><slot name="help" /></div>
      <p class="shrink-0 tabular-nums">{{ sizeLabel }}</p>
    </div>
  </div>
</template>
