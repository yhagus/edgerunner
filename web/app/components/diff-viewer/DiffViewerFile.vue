<script setup lang="ts">
import { useIntersectionObserver } from '@vueuse/core'
import { describeError } from '~/api/api-error'

/** What changed in one file. */
const props = defineProps<{
  file: GitFileDiff
  layout: 'unified' | 'split'
  loadFile?: (path: string) => Promise<GitFileDiff | undefined>
}>()

defineSlots<{ actions?(props: { file: GitFileDiff }): unknown }>()

const badges: Record<string, { label: string; color: 'success' | 'error' | 'info' }> = {
  added: { label: 'Added', color: 'success' },
  deleted: { label: 'Deleted', color: 'error' },
  renamed: { label: 'Renamed', color: 'info' },
}

const bodyId = useId()
const collapsed = ref(false)

/** Replaces a file that came incomplete. */
const loadedFile = shallowRef<GitFileDiff>()
const loadFailure = ref<string>()
const shownFile = computed(() => loadedFile.value ?? props.file)
const canLoadMore = computed(
  () => shownFile.value.truncated && !loadedFile.value && props.loadFile !== undefined,
)

async function handleLoadMore() {
  loadFailure.value = undefined
  try {
    loadedFile.value = await props.loadFile?.(props.file.path)
  } catch (error) {
    loadFailure.value = describeError(error)
  }
}

const unified = computed(() => unifiedDiffText(shownFile.value.hunks))
const split = computed(() => splitDiffText(shownFile.value.hunks))

/** A new or deleted file has one side only, which gets the whole width. */
const isSplit = computed(
  () => props.layout === 'split' && !['added', 'deleted'].includes(props.file.change),
)

/** Why there are no lines to show. */
const reasonWithoutLines = computed(() => {
  const { binary, change, hunks, newMode, oldMode, truncated } = shownFile.value
  if (binary) return 'A binary file, which cannot be compared as text.'
  if (hunks.length > 0) return undefined
  if (truncated) return 'This diff is not shown because it is large.'
  if (change === 'renamed') return 'Renamed without other changes.'
  if (change === 'modified' && oldMode !== newMode) return 'Only the file mode changed.'
  return 'The file is empty.'
})

const modeChange = computed(() => {
  const { newMode, oldMode } = shownFile.value
  return oldMode && newMode && oldMode !== newMode ? `${oldMode} → ${newMode}` : undefined
})

// A diff can have a thousand files. Each one is laid out when it comes into
// sight, and until then keeps the height that it will have.
const body = useTemplateRef('body')
const wasSeen = ref(false)
const { stop } = useIntersectionObserver(body, ([entry]) => {
  if (!entry?.isIntersecting) return
  wasSeen.value = true
  stop()
})
const estimatedHeight = computed(() => {
  const { lines, hunks } = isSplit.value ? split.value.before : unified.value
  return `${(lines.length + hunks.length) * codeLineHeight}px`
})
</script>

<template>
  <section :aria-label="file.path" class="overflow-clip rounded-md border border-default">
    <div
      class="sticky top-0 z-10 flex flex-wrap items-center gap-x-3 gap-y-1 bg-muted px-2 py-1.5 text-sm"
      :class="{ 'border-b border-default': !collapsed }"
    >
      <UButton
        icon="i-lucide-chevron-down"
        color="neutral"
        variant="ghost"
        :aria-label="`Changes in ${file.path}`"
        :aria-expanded="!collapsed"
        :aria-controls="bodyId"
        :ui="{ leadingIcon: collapsed ? '-rotate-90' : '' }"
        @click="collapsed = !collapsed"
      />
      <p class="min-w-0 flex-1 font-mono text-xs wrap-anywhere text-highlighted">
        <template v-if="file.oldPath">
          <span class="text-muted">{{ file.oldPath }}</span>
          <span aria-label="renamed to"> → </span>
        </template>
        {{ file.path }}
      </p>
      <span v-if="modeChange" class="font-mono text-xs text-muted">{{ modeChange }}</span>
      <UBadge v-if="badges[file.change]" v-bind="badges[file.change]" variant="subtle" />
      <DiffViewerCounts :additions="file.additions" :deletions="file.deletions" />
      <slot name="actions" :file="file" />
    </div>

    <div v-show="!collapsed" :id="bodyId" ref="body">
      <p v-if="reasonWithoutLines" class="px-3 py-4 text-sm text-muted">
        {{ reasonWithoutLines }}
      </p>
      <div v-else-if="!wasSeen" :style="{ height: estimatedHeight }" />
      <DiffViewerText
        v-else-if="!isSplit"
        :label="`Changes in ${file.path}`"
        :path="file.path"
        :text="unified"
        :numbers="['oldNumber', 'newNumber']"
      />
      <div v-else class="grid grid-cols-2 divide-x divide-default">
        <DiffViewerText
          :label="`${file.path} before`"
          :path="file.oldPath || file.path"
          :text="split.before"
          :numbers="['oldNumber']"
        />
        <DiffViewerText
          :label="`${file.path} after`"
          :path="file.path"
          :text="split.after"
          :numbers="['newNumber']"
        />
      </div>

      <div
        v-if="shownFile.truncated"
        class="flex flex-wrap items-center gap-3 border-t border-default bg-warning/10 px-3 py-2 text-sm"
      >
        <p>
          {{
            canLoadMore
              ? 'Not all changes of this file are shown.'
              : 'This file has more changes than can be shown.'
          }}
        </p>
        <UButton
          v-if="canLoadMore"
          label="Load more"
          :aria-label="`Load more changes of ${file.path}`"
          color="neutral"
          variant="outline"
          loading-auto
          @click="handleLoadMore"
        />
        <p v-if="loadFailure" role="alert" class="text-error">{{ loadFailure }}</p>
      </div>
    </div>
  </section>
</template>
