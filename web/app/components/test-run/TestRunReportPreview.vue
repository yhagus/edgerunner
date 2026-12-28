<script setup lang="ts">
const props = defineProps<{ run: TestRun }>()
const open = ref(false)
const api = useApi()
const report = ref<import('~/api/api-client').Schemas['TestRunReportPreview']>()
const error = ref(false)
watch(open, async (isOpen) => {
  if (!isOpen) return
  error.value = false
  report.value = undefined
  try {
    const response = await api.GET('/api/v1/projects/{projectId}/test-runs/{id}/report-preview', {
      params: { path: { projectId: props.run.projectId, id: props.run.id } },
    })
    report.value = response.data
    error.value = Boolean(response.error)
  } catch {
    error.value = true
  }
})
const passRate = computed(() => (report.value ? reportPassRate(report.value.counts) : 'N/A'))
const unfinished = computed(() => {
  if (!report.value) return 0
  const { total, passed, failed, flaky, skipped } = report.value.counts
  return Math.max(0, total - passed - failed - flaky - skipped)
})
const interrupted = computed(
  () =>
    report.value !== undefined &&
    (['cancelled', 'timed_out', 'error'].includes(report.value.status) ||
      (report.value.status === 'failed' && report.value.failureCode !== 'TESTS_FAILED')),
)
</script>

<template>
  <UModal
    v-model:open="open"
    title="Test Run Report preview"
    description="Private, read-only summary"
  >
    <UButton label="Preview report" color="neutral" variant="outline" icon="i-lucide-eye" />
    <template #body>
      <p v-if="error">The report preview could not load.</p>
      <p v-else-if="!report">Loading report preview…</p>
      <p v-else-if="['queued', 'running'].includes(report.status)">
        This Test Run is still in progress. A final report is available after it ends.
      </p>
      <div v-else class="space-y-4">
        <p>Recorded outcome: {{ report.status }}</p>
        <p v-if="interrupted">
          Execution was cut short; the recorded tests do not represent a complete run.
        </p>
        <p v-if="report.failureMessage">{{ report.failureMessage }}</p>
        <dl class="grid grid-cols-2 gap-3 tabular-nums">
          <div>
            <dt>Pass Rate</dt>
            <dd>{{ passRate }}</dd>
          </div>
          <div>
            <dt>Total tests</dt>
            <dd>{{ report.counts.total }}</dd>
          </div>
          <div>
            <dt>Passed</dt>
            <dd>{{ report.counts.passed }} passed</dd>
          </div>
          <div>
            <dt>Failed</dt>
            <dd>{{ report.counts.failed }} failed</dd>
          </div>
          <div>
            <dt>Flaky</dt>
            <dd>{{ report.counts.flaky }} flaky</dd>
          </div>
          <div>
            <dt>Skipped</dt>
            <dd>{{ report.counts.skipped }} skipped</dd>
          </div>
          <div>
            <dt>Unfinished</dt>
            <dd>{{ unfinished }} unfinished</dd>
          </div>
          <div>
            <dt>Duration</dt>
            <dd>
              {{
                report.startedAt && report.finishedAt
                  ? durationText(report.durationMs)
                  : 'Unavailable'
              }}
            </dd>
          </div>
          <div>
            <dt>Completed</dt>
            <dd>
              <NuxtTime v-if="report.finishedAt" :datetime="report.finishedAt" /><template v-else
                >Unavailable</template
              >
            </dd>
          </div>
        </dl>
        <p v-if="report.resultsTruncated">
          Individual test details were truncated. Counts cover the full Test Run.
        </p>
        <p>Individual test details are unavailable in this summary.</p>
      </div>
    </template>
  </UModal>
</template>
