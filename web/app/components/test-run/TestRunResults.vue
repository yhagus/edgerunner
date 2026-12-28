<script setup lang="ts">
import { useThrottleFn } from '@vueuse/core'

/** The tests of a Test Run in the order in which they started, also while it goes on. */
const props = defineProps<{
  run: TestRun
  /** Changes whenever there may be other results. */
  version: number
}>()

const pageSize = 50
/** Slow enough for a whole team behind one address to stay below the API's request limit. */
const refreshIntervalMilliseconds = 3_000

const { listResults, projectId } = useTestRuns()
const { can } = useProjectPermissions()

const status = ref<TestResultStatus>()
const page = ref(1)

const listLatest = keepLastAnswer((query: { status?: string; page: number; limit: number }) =>
  listResults(props.run.id, query),
)
const { data, error, refresh } = useAsyncData(
  `test-run-results-${props.run.id}`,
  () => listLatest({ status: status.value, page: page.value, limit: pageSize }),
  { watch: [status, page] },
)

const refreshSoon = useThrottleFn(() => refresh(), refreshIntervalMilliseconds, true)
watch(
  () => props.version,
  () => void refreshSoon(),
)

/** The state of the tests without an end. How many of them started is not known. */
const unfinishedStatus = computed((): TestResultStatus | undefined => {
  if (props.run.counts.total <= endedTests(props.run.counts)) return undefined
  return isActiveTestRun(props.run) ? 'running' : 'interrupted'
})

/** Every state that tests of this run are in. */
const filters = computed(() => {
  const { total, passed, failed, flaky, skipped } = props.run.counts
  const statuses: { value: TestResultStatus; count: number }[] = [
    { value: 'failed', count: failed },
    { value: 'flaky', count: flaky },
    { value: 'passed', count: passed },
    { value: 'skipped', count: skipped },
  ]
  return {
    total,
    statuses: statuses.filter(({ count, value }) => count > 0 || value === status.value),
    unfinished: unfinishedStatus.value,
  }
})

const emptyText = computed(() => {
  if (status.value) return 'No test has this status.'
  return isActiveTestRun(props.run) ? 'No test has started yet.' : 'No test ran.'
})

const iconClasses: Partial<Record<TestResultStatus, string>> = {
  failed: 'text-error',
  flaky: 'text-warning',
  passed: 'text-success',
}

function choose(chosen: TestResultStatus | undefined) {
  status.value = chosen
  page.value = 1
}

function specLink({ file, line }: TestRunResult) {
  return qaAssetLink(projectId, {
    path: file,
    ...(props.run.assetsCommit && { ref: props.run.assetsCommit }),
    ...(line > 0 && { lines: { start: line, end: line } }),
  })
}
/** The agent's runs test files that may never have been committed. */
const linksToSpecs = computed(() => can('qa_assets:read') && props.run.assetsCommit !== '')
</script>

<template>
  <div class="space-y-3">
    <div role="group" aria-label="Filter tests by status" class="flex flex-wrap gap-1">
      <UButton
        :label="`All ${filters.total}`"
        color="neutral"
        :variant="status ? 'ghost' : 'soft'"
        :aria-pressed="!status"
        @click="choose(undefined)"
      />
      <UButton
        v-for="{ value, count } in filters.statuses"
        :key="value"
        :label="`${testResultStatuses[value].label} ${count}`"
        :icon="testResultStatuses[value].icon"
        color="neutral"
        :ui="{ leadingIcon: iconClasses[value] }"
        :variant="status === value ? 'soft' : 'ghost'"
        :aria-pressed="status === value"
        @click="choose(value)"
      />
      <UButton
        v-if="filters.unfinished"
        :label="testResultStatuses[filters.unfinished].label"
        :icon="testResultStatuses[filters.unfinished].icon"
        color="neutral"
        :variant="status === filters.unfinished ? 'soft' : 'ghost'"
        :aria-pressed="status === filters.unfinished"
        @click="choose(filters.unfinished)"
      />
    </div>

    <UAlert
      v-if="run.resultsTruncated"
      color="warning"
      variant="subtle"
      :ui="{ title: 'text-highlighted', description: 'text-default' }"
      title="Not every test is listed here"
      description="This Test Run has more tests than the platform lists. The counts are complete, and the HTML report has them all."
    />

    <RequestError v-if="error" title="The tests could not load" :error="error" @retry="refresh()" />
    <div v-else-if="!data" role="status" aria-label="Loading the tests">
      <USkeleton class="h-32 w-full" />
    </div>
    <p v-else-if="data.items.length === 0" class="py-6 text-center text-sm text-muted">
      {{ emptyText }}
    </p>
    <ul
      v-else
      role="list"
      aria-label="Tests"
      class="divide-y divide-default rounded-md border border-default"
    >
      <TestRunResultItem
        v-for="result in data.items"
        :key="result.id"
        :run="run"
        :result="result"
        :spec-link="linksToSpecs ? specLink(result) : undefined"
      />
    </ul>

    <UPagination
      v-if="data && data.total > pageSize"
      v-model:page="page"
      :total="data.total"
      :items-per-page="pageSize"
      class="flex justify-end"
    />
  </div>
</template>
