<script setup lang="ts">
import { useLocalStorage, useMediaQuery } from '@vueuse/core'

/**
 * Shows what changed in a set of files, unified or split. The user's choice
 * between the two is remembered in the browser.
 *
 * `loadFile` returns the diff of one file alone, for a file that came
 * `truncated`. Leave it out when there is no more to get. The `file-actions`
 * slot adds links or buttons to the header of each file.
 */
const props = defineProps<{
  diff: GitDiff
  loadFile?: (path: string) => Promise<GitFileDiff | undefined>
}>()

defineSlots<{ 'file-actions'?(props: { file: GitFileDiff }): unknown }>()

type Layout = 'unified' | 'split'

const layouts = [
  { label: 'Unified', value: 'unified' },
  { label: 'Split', value: 'split' },
]
const preferredLayout = useLocalStorage<Layout>('diff-layout', 'unified')
// Two columns of code need the room.
const isWide = useMediaQuery('(min-width: 1024px)')
const layout = computed(() => (isWide.value ? preferredLayout.value : 'unified'))

const additions = computed(() => props.diff.files.reduce((sum, file) => sum + file.additions, 0))
const deletions = computed(() => props.diff.files.reduce((sum, file) => sum + file.deletions, 0))
const summary = computed(() => {
  const { totalFiles } = props.diff
  return totalFiles === 1 ? '1 file changed' : `${totalFiles} files changed`
})
</script>

<template>
  <div class="space-y-3">
    <div class="flex min-h-8 flex-wrap items-center gap-3 text-sm">
      <p class="font-medium text-highlighted">{{ summary }}</p>
      <DiffViewerCounts v-if="!diff.truncated" :additions="additions" :deletions="deletions" />
      <URadioGroup
        v-if="isWide && diff.files.length > 0"
        v-model="preferredLayout"
        :items="layouts"
        orientation="horizontal"
        aria-label="Layout of the diff"
        class="ms-auto"
      />
    </div>
    <p v-if="diff.truncated" class="rounded-md bg-warning/10 px-3 py-2 text-sm">
      Only the first {{ diff.files.length }} files are shown. Limit the diff to a directory to see
      the others.
    </p>
    <DiffViewerFile
      v-for="file in diff.files"
      :key="file.path"
      :file="file"
      :layout="layout"
      :load-file="loadFile"
    >
      <template #actions="slotProps">
        <slot name="file-actions" v-bind="slotProps" />
      </template>
    </DiffViewerFile>
  </div>
</template>
