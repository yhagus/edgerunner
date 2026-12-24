<script setup lang="ts">
/** The latest output of a Test Run. Follows it, unless the user scrolled up to read. */
const props = defineProps<{ lines: TestRunLogLine[] }>()

const log = useTemplateRef('log')
/** Closer to the end than this counts as being there. */
const endTolerancePixels = 24
let isAtEnd = true

function handleScroll() {
  if (!log.value) return
  const { scrollHeight, scrollTop, clientHeight } = log.value
  isAtEnd = scrollHeight - scrollTop - clientHeight < endTolerancePixels
}

watch(
  () => props.lines,
  () => {
    if (isAtEnd && log.value) log.value.scrollTop = log.value.scrollHeight
  },
  { flush: 'post' },
)

const lineClasses = {
  stdout: '',
  stderr: 'border-s-2 border-warning ps-2',
  gap: 'my-1 font-sans text-muted italic',
} as const
</script>

<template>
  <div class="space-y-2">
    <p v-if="(lines[0]?.number ?? 0) > 0" class="text-sm text-muted">
      Only the latest {{ shownLogLines }} lines. The Test Artifact run.log will have all of them.
    </p>
    <div
      ref="log"
      role="log"
      aria-live="off"
      aria-label="Output"
      tabindex="0"
      class="h-[32rem] overflow-auto rounded-md border border-default p-3 font-mono text-xs leading-5 whitespace-pre-wrap"
      @scroll.passive="handleScroll"
    >
      <p v-if="lines.length === 0" class="font-sans text-sm text-muted">No output yet</p>
      <div v-for="{ number, text, source } in lines" :key="number" :class="lineClasses[source]">
        {{ text || '&nbsp;' }}
      </div>
    </div>
  </div>
</template>
