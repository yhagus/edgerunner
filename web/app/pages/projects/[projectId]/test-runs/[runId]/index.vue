<script setup lang="ts">
import type { TabsItem } from '@nuxt/ui'

/** One Test Run: how it goes on or ended, its tests, output, Test Artifacts and settings. */
definePageMeta({ permission: 'test_runs:read' })

const route = useRoute()
const router = useRouter()
const { projectId } = useTestRuns()
// Another Test Run renders this page anew, so its ID is fixed.
const runId = String(route.params.runId)

const { run, progress, resultsVersion, streamStatus, error, refresh, cancel } = useTestRun(runId)
const isActive = computed(() => run.value !== undefined && isActiveTestRun(run.value))

const tabs: TabsItem[] = [
  { label: 'Tests', value: 'tests', icon: 'i-lucide-list-checks', slot: 'tests' },
  { label: 'Artifacts', value: 'artifacts', icon: 'i-lucide-package', slot: 'artifacts' },
  { label: 'Output', value: 'output', icon: 'i-lucide-square-terminal', slot: 'output' },
]
/** In the address, so that the way back from a Test Artifact leads to the same tab. */
const tab = computed({
  get: () => tabs.find(({ value }) => value === route.query.tab)?.value ?? 'tests',
  set: (value) => void router.replace({ query: { tab: value } }),
})
</script>

<template>
  <div class="space-y-6">
    <UButton
      :to="testRunsLink(projectId)"
      label="All Test Runs"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />

    <RequestError
      v-if="error"
      title="The Test Run could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!run" role="status" aria-label="Loading the Test Run" class="space-y-3">
      <USkeleton class="h-10 w-full max-w-lg" />
      <USkeleton class="h-64 w-full" />
    </div>
    <template v-else>
      <TestRunHeader :run="run" :cancel="cancel" />
      <SharingEligibility
        :project-id="projectId"
        :source-id="runId"
        source="run"
        :revision="run.status"
      />
      <TestRunFailure v-if="run.failure" :run="run" :failure="run.failure" />
      <TestRunActivity
        v-if="isActive"
        :run="run"
        :progress="progress"
        :stream-status="streamStatus"
      />

      <div class="grid items-start gap-6 xl:grid-cols-[minmax(0,1fr)_20rem]">
        <UTabs
          v-model="tab"
          :items="tabs"
          variant="link"
          color="neutral"
          class="min-w-0"
          :ui="{ content: 'pt-2' }"
        >
          <template #tests>
            <TestRunResults :run="run" :version="resultsVersion" />
          </template>
          <template #artifacts>
            <TestRunArtifacts :run="run" />
          </template>
          <template #output>
            <TestRunOutput :run="run" :progress="progress" />
          </template>
        </UTabs>
        <TestRunDetails :run="run" />
      </div>
    </template>
  </div>
</template>
