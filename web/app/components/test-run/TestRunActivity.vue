<script setup lang="ts">
import { useNow } from '@vueuse/core'
import type { LiveStreamStatus } from '~/utils/live-stream'

/** How far a Test Run is that is not over yet, with a live preview of its browser. */
const props = defineProps<{
  run: TestRun
  progress: TestRunProgress
  streamStatus: LiveStreamStatus
}>()

const takeover = useTakeover(props.run.id, () => props.progress.takeover)

const now = useNow({ interval: 1000 })
const elapsed = computed(() => {
  if (!props.run.startedAt) return undefined
  const milliseconds = now.value.getTime() - Date.parse(props.run.startedAt)
  // Counts whole seconds. There is nothing to show in the first one.
  return milliseconds < 1000 ? undefined : Math.floor(milliseconds / 1000) * 1000
})

const phase = computed(() => {
  const { run, progress } = props
  if (run.status === 'queued') return 'Queued'
  if (run.cancelRequestedAt) return 'Stopping. This takes a few seconds.'
  if (progress.isSavingArtifacts) return 'Saving the Test Artifacts'
  if (run.counts.total === 0) return 'Starting Playwright'
  return `${endedTests(run.counts)} of ${run.counts.total} tests done`
})

const shownRunningTests = 5
const otherRunningTests = computed(() => props.progress.runningTests.length - shownRunningTests)
</script>

<template>
  <section
    aria-label="Progress"
    class="space-y-3 rounded-md border border-default bg-elevated/25 p-4"
  >
    <div class="flex flex-wrap items-baseline justify-between gap-2 text-sm">
      <div role="status">
        <p class="font-medium text-highlighted">{{ phase }}</p>
        <RunnerWait
          v-if="run.status === 'queued' && run.waitingForRunnerSince"
          :since="run.waitingForRunnerSince"
        />
      </div>
      <p v-if="elapsed !== undefined" class="text-muted tabular-nums">
        {{ durationText(elapsed) }}
      </p>
    </div>
    <UProgress
      :model-value="run.counts.total > 0 ? endedTests(run.counts) : null"
      :max="run.counts.total || 1"
      :color="run.counts.failed > 0 ? 'error' : 'primary'"
      aria-label="Tests done"
    />
    <ul
      v-if="progress.runningTests.length > 0"
      role="list"
      aria-label="Running now"
      class="space-y-1 text-sm"
    >
      <li
        v-for="test in progress.runningTests.slice(0, shownRunningTests)"
        :key="test.id"
        class="flex items-baseline gap-2"
      >
        <UIcon
          name="i-lucide-loader-circle"
          class="size-3.5 shrink-0 self-center text-info motion-safe:animate-spin"
        />
        <span class="min-w-0 truncate">{{ test.title }}</span>
        <span class="truncate font-mono text-xs text-muted max-sm:hidden">{{ test.file }}</span>
      </li>
      <li v-if="otherRunningTests > 0" class="text-muted">and {{ otherRunningTests }} more</li>
    </ul>
    <p v-if="streamStatus === 'reconnecting'" role="status" class="text-sm">
      The live connection broke. Connecting again…
    </p>
    <p v-else-if="streamStatus === 'refused'" role="status" class="text-sm">
      Live progress is not available. This page asks for news every few seconds instead.
    </p>
    <TakeoverPreview
      v-if="run.preview !== 'none'"
      :run="run"
      :takeover="takeover"
      class="max-w-4xl"
    />
  </section>
</template>
