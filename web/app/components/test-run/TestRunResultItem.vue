<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router'

/** One test of a Test Run with the error of its latest failure. */
const props = defineProps<{
  run: TestRun
  result: TestRunResult
  /** The place of the test in its Test Spec. */
  specLink?: RouteLocationRaw
}>()

const headingId = useId()
const badge = computed(() => {
  const { status } = props.result
  return testResultStatuses[isTestResultStatus(status) ? status : 'interrupted']
})
const place = computed(() => {
  const { file, line } = props.result
  return line > 0 ? `${file}:${line}` : file
})
const error = computed(() => plainText(props.result.error).trim())
</script>

<template>
  <li :aria-labelledby="headingId" class="space-y-2 px-3 py-2">
    <div class="flex flex-wrap items-start gap-3">
      <UBadge v-bind="badge" variant="subtle" class="shrink-0" />
      <div class="min-w-0 flex-1 basis-32">
        <p :id="headingId" class="text-sm font-medium wrap-anywhere text-highlighted">
          {{ result.title }}
        </p>
        <p class="font-mono text-xs break-all text-muted">
          <ULink v-if="specLink" :to="specLink" class="hover:underline">{{ place }}</ULink>
          <template v-else>{{ place }}</template>
        </p>
      </div>
      <p class="shrink-0 text-right text-xs text-muted tabular-nums">
        <span v-if="result.durationMs > 0">{{ durationText(result.durationMs) }}</span>
        <span v-if="result.attempts > 1" class="block">{{ result.attempts }} attempts</span>
      </p>
      <TestRunModal :run="run" :result="result" />
    </div>
    <pre
      v-if="error"
      tabindex="0"
      :aria-label="`Error of ${result.title}`"
      class="max-h-64 overflow-auto rounded-md bg-elevated p-3 font-mono text-xs whitespace-pre-wrap"
      >{{ error }}</pre>
  </li>
</template>
