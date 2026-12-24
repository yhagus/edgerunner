<script setup lang="ts">
import { EditorView, lineNumbers } from '@codemirror/view'

/** The stored lines of a code reference, with the line numbers of the file. */
const props = defineProps<{
  reference: Pick<QaFindingCodeReference, 'path' | 'startLine' | 'excerpt'>
}>()

const container = useTemplateRef('container')

const theme = EditorView.theme({
  '.cm-scroller': { overflow: 'auto' },
  '.cm-content': { padding: '0.5rem 0' },
})

useCodeView(container, () => {
  const { path, startLine, excerpt } = props.reference
  return {
    lines: excerpt.split(/\r?\n/),
    path,
    extensions: [
      lineNumbers({ formatNumber: (number) => String(number + startLine - 1) }),
      EditorView.contentAttributes.of({ 'aria-label': `Copy of ${path}`, inputmode: 'none' }),
      theme,
    ],
  }
})
</script>

<template>
  <div ref="container" />
</template>
