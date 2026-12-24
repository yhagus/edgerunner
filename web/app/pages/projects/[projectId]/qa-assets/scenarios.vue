<script setup lang="ts">
/** The Scenarios of a Project, with their cases and the Test Specs that implement them. */
definePageMeta({ permission: 'qa_assets:read' })

const pageSize = 20

const route = useRoute()
const { can } = usePermissions()
const { linkTo } = useQaAssets()
const { listScenarios, listTestSpecs, projectId } = useScenarios()

// The URL holds the filters and page, so that a reload or link restores them.
const page = computed(() => Math.max(1, Math.trunc(Number(route.query.page)) || 1))
const filter = computed(() => scenarioFilterOf(route.query))
const isFiltered = computed(() => Object.keys(filter.value).length > 0)

const { data, error, refresh } = useAsyncData(
  `scenarios-${projectId}`,
  () => listScenarios({ ...filter.value, page: page.value, limit: pageSize }),
  { watch: [filter, page] },
)
const { data: testSpecs } = useAsyncData(`scenario-test-specs-${projectId}`, () => listTestSpecs())
const testSpecsByPath = computed(
  () => new Map((testSpecs.value ?? []).map((spec) => [spec.path, spec])),
)
</script>

<template>
  <div class="space-y-4">
    <div class="flex flex-wrap items-center gap-2">
      <QaAssetTabs current="scenarios" />
      <UButton
        v-if="can('qa_assets:update')"
        label="New Scenario"
        icon="i-lucide-plus"
        :to="linkTo({ view: 'new', path: 'scenarios' })"
        class="ms-auto"
      />
    </div>
    <ScenarioFilters :filter="filter" />

    <RequestError
      v-if="error"
      title="The Scenarios could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!data" role="status" aria-label="Loading the Scenarios">
      <USkeleton class="h-40 w-full" />
    </div>
    <UEmpty
      v-else-if="data.items.length === 0 && isFiltered"
      variant="outline"
      icon="i-lucide-filter-x"
      title="No Scenario matches"
      :actions="[
        {
          label: 'Show all Scenarios',
          color: 'neutral',
          variant: 'outline',
          to: scenariosLink(projectId),
        },
      ]"
    />
    <ScenarioHowTo v-else-if="data.items.length === 0" />
    <template v-else>
      <ul
        role="list"
        aria-label="Scenarios"
        class="divide-y divide-default rounded-md border border-default"
      >
        <ScenarioItem
          v-for="scenario in data.items"
          :key="scenario.path"
          :scenario="scenario"
          :test-specs="testSpecsByPath"
          :tags="filter.tags"
        />
      </ul>
      <div v-if="data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} Scenarios</p>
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
