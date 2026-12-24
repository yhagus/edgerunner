<script setup lang="ts">
import { markdown, markdownLanguage } from '@codemirror/lang-markdown'
import { yamlFrontmatter } from '@codemirror/lang-yaml'
import { HighlightStyle, syntaxHighlighting } from '@codemirror/language'
import { EditorView, placeholder as placeholderText } from '@codemirror/view'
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

// The variables of Nuxt UI follow the light and dark theme on their own.
const theme = EditorView.theme({
  '&': { backgroundColor: 'transparent', color: 'var(--ui-text)' },
  '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.6' },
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
    color: readableColor('var(--ui-primary)'),
  },
  { tag: tags.monospace, color: readableColor('var(--ui-success)') },
  { tag: [tags.processingInstruction, tags.meta, tags.comment], color: 'var(--ui-text-muted)' },
])

const extensions = [
  yamlFrontmatter({ content: markdown({ base: markdownLanguage }) }),
  syntaxHighlighting(highlighting),
  theme,
  EditorView.lineWrapping,
  placeholderText(props.placeholder ?? ''),
  EditorView.contentAttributes.of({ spellcheck: 'true' }),
]
</script>

<template>
  <TextEditor
    v-model="text"
    :label="label"
    :max-bytes="maxBytes"
    :extensions="extensions"
    :error="error"
    :readonly="readonly"
  >
    <template #help><slot name="help" /></template>
  </TextEditor>
</template>
