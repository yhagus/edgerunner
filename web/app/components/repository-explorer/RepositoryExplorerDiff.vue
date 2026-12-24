<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

/** The diff of a commit or comparison, with links to its files. */
const props = defineProps<{
  diff: GitDiff
  /** The file or directory that the diff is limited to. */
  path?: string
  loadFile: (path: string) => Promise<GitFileDiff | undefined>
  fileLink: (file: GitFileDiff) => RouteLocationRaw
}>()

/** The API already gave all it can of a file that was asked for alone. */
const isOneFile = computed(() => props.diff.files.some(({ path }) => path === props.path))
</script>

<template>
  <UEmpty
    v-if="diff.files.length === 0"
    variant="outline"
    icon="i-lucide-equal"
    title="No changes"
    :description="path ? `Nothing changed in ${path}.` : 'Both sides have the same files.'"
  />
  <DiffViewer v-else :diff="diff" :load-file="isOneFile ? undefined : loadFile">
    <template #file-actions="{ file }">
      <UButton
        label="View file"
        :aria-label="`View file ${file.path}`"
        color="neutral"
        variant="link"
        :to="fileLink(file)"
      />
    </template>
  </DiffViewer>
</template>
