<script setup lang="ts">
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import { Compartment, EditorState } from '@codemirror/state'
import type { Extension } from '@codemirror/state'
import { EditorView, keymap } from '@codemirror/view'

/**
 * Edits text with an undo history and shows how much of the size limit it
 * uses. `MarkdownEditor` and `CodeEditor` add a language and its look. Fills
 * the height that its flex parent leaves.
 */
const props = defineProps<{
  label: string
  /** Limit of the API, which counts UTF-8 bytes. */
  maxBytes: number
  extensions: Extension
  /** Why the API refused the text. */
  error?: string
  readonly?: boolean
}>()
const text = defineModel<string>({ required: true })

defineSlots<{ help?(): unknown }>()

const bytesPerKilobyte = 1024

const container = useTemplateRef('container')
const hintId = useId()
const givenExtensions = new Compartment()
let view: EditorView | undefined

const size = computed(() => utf8Length(text.value))
const isTooLong = computed(() => size.value > props.maxBytes)
const sizeLabel = computed(() => {
  const used = (size.value / bytesPerKilobyte).toFixed(1)
  return `${used} of ${props.maxBytes / bytesPerKilobyte} KB`
})

const theme = EditorView.theme({
  '&': { flex: '1', minWidth: '0', minHeight: '0' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { overflow: 'auto' },
})

onMounted(() => {
  view = new EditorView({
    parent: container.value ?? undefined,
    doc: text.value,
    extensions: [
      givenExtensions.of(props.extensions),
      // Tab is left alone, so that it still moves the focus.
      keymap.of([...defaultKeymap, ...historyKeymap]),
      history(),
      theme,
      EditorState.readOnly.of(props.readonly),
      EditorView.contentAttributes.of(() => ({
        'aria-label': props.label,
        'aria-describedby': hintId,
      })),
      EditorView.updateListener.of(({ docChanged, state }) => {
        if (docChanged) text.value = state.sliceDoc()
      }),
    ],
  })
})
onBeforeUnmount(() => view?.destroy())

watch(
  () => props.extensions,
  (extensions) => view?.dispatch({ effects: givenExtensions.reconfigure(extensions) }),
)
watch(text, (value) => {
  if (!view || value === view.state.sliceDoc()) return
  view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } })
})
</script>

<template>
  <div class="flex min-h-80 min-w-0 flex-1 flex-col gap-1.5">
    <div
      ref="container"
      class="flex min-h-0 flex-1 overflow-hidden rounded-md bg-default p-px text-sm ring ring-inset focus-within:ring-2"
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
