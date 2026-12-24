<script setup lang="ts">
import { indentWithTab } from '@codemirror/commands'
import type { Language } from '@codemirror/language'
import { EditorState } from '@codemirror/state'
import type { Extension } from '@codemirror/state'
import { EditorView, keymap, lineNumbers } from '@codemirror/view'

/**
 * Edits one source file with the look and search of `SourceViewer`. The path
 * decides the language, and may change. Line endings stay as they are.
 */
const props = defineProps<{
  label: string
  path: string
  /** Limit of the API, which counts UTF-8 bytes. */
  maxBytes: number
  /** Why the API refused the text. */
  error?: string
}>()
const text = defineModel<string>({ required: true })

const language = shallowRef<Language>()
watch(
  () => props.path,
  async (path) => {
    const loaded = await loadLanguage(path)
    // The path may have changed meanwhile.
    if (path === props.path) language.value = loaded
  },
  { immediate: true },
)

const theme = EditorView.theme({ '.cm-content': { padding: '0.5rem 0' } })

const lineEndings = [
  EditorState.lineSeparator.of(lineSeparatorOf(text.value)),
  // Pasted text gets the line endings of the file.
  EditorView.clipboardInputFilter.of((pasted, { lineBreak }) =>
    pasted.replace(/\r\n?|\n/g, lineBreak),
  ),
]

const extensions = computed((): Extension => [
  theme,
  codeAppearance,
  codeSearch,
  lineNumbers(),
  lineEndings,
  keymap.of([indentWithTab]),
  language.value ?? [],
])
</script>

<template>
  <TextEditor
    v-model="text"
    :label="label"
    :max-bytes="maxBytes"
    :extensions="extensions"
    :error="error"
  >
    <template #help>To leave the editor with the keyboard, press Escape and then Tab.</template>
  </TextEditor>
</template>
