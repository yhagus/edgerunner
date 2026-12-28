<script setup lang="ts">
const props = defineProps<{
  report: import('~/api/api-client').Schemas['TestRunReportPreview']
  draft: { title: string; summary: string; limitations: string; recommendation: string }
}>()
const unfinished = computed(() => {
  const { total, passed, failed, flaky, skipped } = props.report.counts
  return Math.max(0, total - passed - failed - flaky - skipped)
})
const interrupted = computed(
  () =>
    ['cancelled', 'timed_out', 'error'].includes(props.report.status) ||
    (props.report.status === 'failed' && props.report.failureCode !== 'TESTS_FAILED'),
)
</script>

<template>
  <article class="space-y-3">
    <h2 class="text-xl font-semibold">{{ draft.title || 'Test Run Report' }}</h2>
    <p class="whitespace-pre-wrap">{{ draft.summary }}</p>
    <p>Recorded outcome: {{ report.status }}</p>
    <p v-if="interrupted">
      Execution was cut short; the recorded tests do not represent a complete run.
    </p>
    <p>Pass Rate: {{ reportPassRate(report.counts) }}</p>
    <p>
      {{ report.counts.total }} total · {{ report.counts.passed }} passed ·
      {{ report.counts.failed }} failed · {{ report.counts.flaky }} flaky ·
      {{ report.counts.skipped }} skipped · {{ unfinished }} unfinished
    </p>
    <p>
      Duration:
      {{ report.startedAt && report.finishedAt ? durationText(report.durationMs) : 'Unavailable' }}
    </p>
    <p v-if="report.failureMessage">{{ report.failureMessage }}</p>
    <p v-if="report.resultsTruncated">
      Individual test details were truncated. Counts cover the full Test Run.
    </p>
    <section v-if="draft.limitations">
      <h3>Known limitations</h3>
      <p class="whitespace-pre-wrap">{{ draft.limitations }}</p>
    </section>
    <section v-if="draft.recommendation">
      <h3>Recommendation</h3>
      <p class="whitespace-pre-wrap">{{ draft.recommendation }}</p>
    </section>
  </article>
</template>
