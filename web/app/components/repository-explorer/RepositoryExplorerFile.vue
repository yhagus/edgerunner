<script setup lang="ts">
/** The content of a file, or why there is none to show. */
const props = defineProps<{ file: GitFile }>()
const lines = defineModel<LineRange>('lines')

const lineCount = computed(() => props.file.content.replace(/\n$/, '').split('\n').length)

const linesBeyondEnd = computed(() => {
  if (!lines.value || lines.value.start <= lineCount.value) return undefined
  return props.file.truncated
    ? `Line ${lines.value.start} is beyond the part that is shown.`
    : `This version of the file has no line ${lines.value.start}. It ends at line ${lineCount.value}.`
})

const placeholder = computed(() => {
  const { binary, content, kind, size, truncated } = props.file
  if (kind === 'symlink') {
    return {
      icon: 'i-lucide-file-symlink',
      title: 'This is a symbolic link',
      description: `It points to ${content}`,
    }
  }
  if (binary) {
    return {
      icon: 'i-lucide-file-digit',
      title: 'This is a binary file',
      description: `It has ${byteSize(size)} and cannot be shown as text.`,
    }
  }
  if (truncated && !content) {
    return {
      icon: 'i-lucide-file-warning',
      title: 'This file is too large to show',
      description: `It has ${byteSize(size)}.`,
    }
  }
  if (!content) {
    return { icon: 'i-lucide-file', title: 'This file is empty', description: undefined }
  }
  return undefined
})
</script>

<template>
  <UEmpty
    v-if="placeholder"
    variant="naked"
    v-bind="placeholder"
    :ui="{ description: 'wrap-anywhere' }"
  />
  <template v-else>
    <p
      v-if="linesBeyondEnd"
      role="alert"
      class="border-b border-default bg-warning/10 px-3 py-2 text-sm"
    >
      {{ linesBeyondEnd }}
    </p>
    <p v-if="file.truncated" class="border-b border-default bg-warning/10 px-3 py-2 text-sm">
      This file has {{ byteSize(file.size) }}. Only its first {{ lineCount }} lines are shown.
    </p>
    <SourceViewer v-model:lines="lines" :content="file.content" :path="file.path" />
    <p class="border-t border-default px-3 py-1 text-xs text-muted tabular-nums">
      {{ lineCount }} {{ lineCount === 1 ? 'line' : 'lines' }}, {{ byteSize(file.size) }}
    </p>
  </template>
</template>
