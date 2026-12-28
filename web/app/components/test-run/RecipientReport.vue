<script setup lang="ts">
const props = defineProps<{
  branding?: import('~/api/api-client').Schemas['ReportBranding']
  report: import('~/api/api-client').Schemas['TestRunReportPreview']
  draft: { title: string; summary: string; limitations: string; recommendation: string }
  results?: { title: string; status: string; failure: string }[]
  showResults?: boolean
  resultsFiltered?: boolean
  qaNotes?: string
  hideSummary?: boolean
  hideDuration?: boolean
  hideQaNotes?: boolean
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
    <ReportBrandingHeader :branding="branding" />
    <h2 class="text-xl font-semibold">{{ draft.title || 'Test Run Report' }}</h2>
    <p v-if="!hideSummary" class="whitespace-pre-wrap">{{ draft.summary }}</p>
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
    <p v-if="!hideDuration">
      Duration:
      {{ report.startedAt && report.finishedAt ? durationText(report.durationMs) : 'Unavailable' }}
    </p>
    <p v-if="report.failureMessage">{{ report.failureMessage }}</p>
    <p v-if="report.resultsTruncated">
      Individual test details were truncated. Counts cover the full Test Run.
    </p>
    <section v-if="showResults">
      <h3>Individual results</h3>
      <p v-if="resultsFiltered">This list is filtered. Counts cover the full Test Run.</p>
      <p v-if="!results?.length">No individual details selected.</p>
      <details v-for="(result, index) in results" :key="index">
        <summary>
          {{ result.title || 'Detail unavailable' }} — {{ result.status || 'unavailable' }}
        </summary>
        <p v-if="result.failure" class="whitespace-pre-wrap">{{ result.failure }}</p>
        <p v-else>Failure detail unavailable or not selected.</p>
      </details>
    </section>
    <section v-if="!hideQaNotes && qaNotes">
      <h3>QA notes</h3>
      <p class="whitespace-pre-wrap">{{ qaNotes }}</p>
    </section>
    <section v-if="draft.limitations">
      <h3>Known limitations</h3>
      <p class="whitespace-pre-wrap">{{ draft.limitations }}</p>
    </section>
    <section v-if="draft.recommendation">
      <h3>Recommendation</h3>
      <p class="whitespace-pre-wrap">{{ draft.recommendation }}</p>
    </section>
    <ReportBrandingFooter :branding="branding" />
  </article>
</template>
