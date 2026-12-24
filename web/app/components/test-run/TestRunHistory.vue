<script setup lang="ts">
import type { TableColumn } from '@nuxt/ui'
import { useTimeoutPoll } from '@vueuse/core'

/** The history of a Project's Test Runs, latest first. */
const pageSize = 20
/** Slow enough for a whole team behind one address to stay below the API's request limit. */
const pollIntervalMilliseconds = 5_000

const route = useRoute()
const { can } = usePermissions()
const { listRuns, projectId } = useTestRuns()

// The URL holds the filters and page, so that a reload or link restores them.
const page = computed(() => Math.max(1, Math.trunc(Number(route.query.page)) || 1))
const filter = computed((): TestRunFilter => {
  const { status, mode, environment, thread, preset, schedule } = route.query
  return {
    status: textOf(status),
    mode: textOf(mode),
    targetEnvironmentId: textOf(environment),
    chatThreadId: textOf(thread),
    runPresetId: textOf(preset),
    scheduledRunId: textOf(schedule),
  }
})
const isFiltered = computed(() => Object.values(filter.value).some(Boolean))
const hasOriginFilter = computed(
  () => Boolean(filter.value.runPresetId) || Boolean(filter.value.scheduledRunId),
)

function textOf(value: unknown): string | undefined {
  return typeof value === 'string' && value ? value : undefined
}

const listLatest = keepLastAnswer(listRuns)
const { data, error, status, refresh } = useAsyncData(
  `test-runs-${projectId}`,
  () => listLatest({ ...filter.value, page: page.value, limit: pageSize }),
  { watch: [filter, page] },
)

// The history has no live events, so it asks again while something goes on.
const hasActiveRun = computed(() => data.value?.items.some(isActiveTestRun) ?? false)
const { pause, resume } = useTimeoutPoll(refresh, pollIntervalMilliseconds, { immediate: false })
watch(hasActiveRun, (isActive) => (isActive ? resume() : pause()), { immediate: true })

const wideOnly = { class: { th: 'hidden md:table-cell', td: 'hidden md:table-cell' } }
const columns: TableColumn<TestRun>[] = [
  { accessorKey: 'status', header: 'Status' },
  { id: 'run', header: 'Test Run', meta: { class: { td: 'w-full whitespace-normal' } } },
  { accessorKey: 'counts', header: 'Tests', meta: wideOnly },
  { accessorKey: 'durationMs', header: 'Duration', meta: wideOnly },
  { accessorKey: 'createdAt', header: 'Launched', meta: wideOnly },
]
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-end justify-between gap-2">
      <TestRunFilters :filter="filter" />
      <UButton
        v-if="can('test_runs:create')"
        label="New Test Run"
        icon="i-lucide-play"
        :to="newTestRunLink(projectId)"
      />
    </div>

    <RequestError
      v-if="error"
      title="The Test Runs could not load"
      :error="error"
      @retry="refresh()"
    />
    <template v-else>
      <UTable
        :data="data?.items ?? []"
        :columns="columns"
        :loading="status === 'pending' && !data"
        :get-row-id="(run) => run.id"
        caption="Test Runs"
        :ui="{ td: 'align-top' }"
        class="rounded-md border border-default"
      >
        <template #loading>Loading Test Runs…</template>
        <template #empty>
          <UEmpty
            v-if="isFiltered"
            variant="naked"
            icon="i-lucide-filter-x"
            title="No Test Run matches"
            :description="
              hasOriginFilter
                ? 'Test Runs of a deleted Run Preset or Scheduled Run still show its name, but only the whole history lists them.'
                : undefined
            "
            :actions="[
              {
                label: 'Show all Test Runs',
                color: 'neutral',
                variant: 'outline',
                to: testRunsLink(projectId),
              },
            ]"
          />
          <UEmpty
            v-else
            variant="naked"
            icon="i-lucide-play"
            title="No Test Runs yet"
            description="A Test Run executes the Test Specs of this Project against a Target Environment, without the agent."
          />
        </template>
        <template #status-cell="{ row: { original: run } }">
          <TestRunStatusBadge :run="run" />
        </template>
        <template #run-cell="{ row: { original: run } }">
          <ULink
            :to="testRunLink(projectId, run.id)"
            class="font-medium wrap-anywhere text-highlighted hover:underline"
          >
            {{ testRunSelection(run) }}
          </ULink>
          <p class="text-muted">{{ testRunMode(run.mode).label }} on {{ run.environment.name }}</p>
          <TestRunOrigin :run="run" class="text-muted" />
          <p v-if="run.status === 'queued' && run.waitingForRunnerSince" class="text-muted">
            Waiting for a runner since <RunnerWaitStart :since="run.waitingForRunnerSince" />
          </p>
          <p class="text-muted md:hidden">
            <TestRunSummary :counts="run.counts" /> ·
            <NuxtTime :datetime="run.createdAt" relative numeric="auto" title />
          </p>
        </template>
        <template #counts-cell="{ row: { original: run } }">
          <TestRunSummary :counts="run.counts" />
        </template>
        <template #durationMs-cell="{ row: { original: run } }">
          <span class="tabular-nums">{{
            run.durationMs ? durationText(run.durationMs) : '–'
          }}</span>
        </template>
        <template #createdAt-cell="{ row: { original: run } }">
          <NuxtTime :datetime="run.createdAt" relative numeric="auto" title />
          <TestRunLauncher :run="run" class="block text-muted" />
        </template>
      </UTable>

      <div v-if="data && data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} Test Runs</p>
        <UPagination
          :page="page"
          :total="data.total"
          :items-per-page="pageSize"
          :to="(target) => ({ query: { ...route.query, page: target } })"
        />
      </div>
    </template>
  </div>
</template>
