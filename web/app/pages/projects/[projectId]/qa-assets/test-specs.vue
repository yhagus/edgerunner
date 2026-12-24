<script setup lang="ts">
/** The Test Specs of a Project by kind and tag, to look at or to run a slice of them. */
definePageMeta({ permission: 'qa_assets:read' })

const pageSize = 20

const route = useRoute()
const router = useRouter()
const { can } = usePermissions()
const { listTestSpecs, projectId } = useScenarios()

// The URL holds the filters and page, so that a reload or link restores them.
const page = computed(() => queryPage(route.query))
const filter = computed({
  get: () => testSpecFilterOf(route.query),
  /** Starts at the first page again. */
  set: (changed) => void router.replace({ query: testSpecQuery(changed) }),
})
const isFiltered = computed(() => hasTestSpecFilter(filter.value))

const { data, error, refresh } = useAsyncData(
  `test-specs-${projectId}`,
  () => listTestSpecs({ ...filter.value, page: page.value, limit: pageSize }),
  { watch: [filter, page] },
)
</script>

<template>
  <div class="space-y-4">
    <QaAssetTabs current="test-specs" />
    <div class="flex flex-wrap items-center justify-between gap-2">
      <TestSpecFilters v-model="filter" />
      <TestSpecRunSlice
        v-if="isFiltered && data && can('test_runs:create')"
        :filter="filter"
        :total="data.total"
      />
    </div>

    <RequestError
      v-if="error"
      title="The Test Specs could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!data" role="status" aria-label="Loading the Test Specs">
      <USkeleton class="h-40 w-full" />
    </div>
    <UEmpty
      v-else-if="data.items.length === 0 && isFiltered"
      variant="outline"
      icon="i-lucide-filter-x"
      title="No Test Spec matches"
      :actions="[
        {
          label: 'Show all Test Specs',
          color: 'neutral',
          variant: 'outline',
          to: testSpecsLink(projectId),
        },
      ]"
    />
    <UEmpty
      v-else-if="data.items.length === 0"
      variant="outline"
      icon="i-lucide-flask-conical"
      title="No Test Specs yet"
      description="A Test Spec is a Playwright file that ends in .spec.ts or .test.ts. The agent can write them in a Chat Thread."
    />
    <template v-else>
      <ul
        role="list"
        aria-label="Test Specs"
        class="divide-y divide-default rounded-md border border-default"
      >
        <TestSpecItem
          v-for="testSpec in data.items"
          :key="testSpec.path"
          :test-spec="testSpec"
          :tags="filter.tags"
        />
      </ul>
      <div v-if="data.total > pageSize" class="flex items-center justify-between gap-4">
        <p class="text-sm text-muted">{{ data.total }} Test Specs</p>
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
