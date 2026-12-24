<script setup lang="ts">
/** The latest Test Specs, each with a checkbox: in their folders, or those that match a filter. */
const props = defineProps<{ folder: string }>()
const selected = defineModel<string[]>({ required: true })

const { projectId, readTree } = useQaAssets()
const { listAllTestSpecs } = useScenarios()
const {
  data: root,
  error,
  refresh,
} = useAsyncData(`test-specs-root-${projectId}`, () => readTree({}))

const { data: testSpecs } = useAsyncData(`test-spec-choices-${projectId}`, () => listAllTestSpecs())
const tagsByPath = computed(
  () => new Map((testSpecs.value ?? []).map(({ path, tags }) => [path, tags])),
)

const filter = ref<TestSpecFilter>({})
const isFiltered = computed(() => hasTestSpecFilter(filter.value))
const {
  data: matches,
  error: matchError,
  refresh: refreshMatches,
} = useAsyncData(
  `test-spec-matches-${projectId}`,
  async () => (isFiltered.value ? listAllTestSpecs(filter.value) : undefined),
  { watch: [filter] },
)

/** Opens the folders that lead to the one to look in first, and that one. */
const firstPath = `${props.folder}/`
</script>

<template>
  <div class="space-y-4">
    <TestSpecFilters v-model="filter" />
    <template v-if="isFiltered">
      <RequestError
        v-if="matchError"
        title="The Test Specs could not load"
        :error="matchError"
        @retry="refreshMatches()"
      />
      <TestSpecMatches v-else-if="matches" v-model="selected" :test-specs="matches" />
      <div v-else role="status" aria-label="Loading the Test Specs">
        <USkeleton class="h-40 w-full" />
      </div>
    </template>
    <RequestError
      v-else-if="error"
      title="The QA Assets could not load"
      :error="error"
      @retry="refresh()"
    />
    <div v-else-if="!root" role="status" aria-label="Loading the QA Assets">
      <USkeleton class="h-40 w-full" />
    </div>
    <TestSpecFolders
      v-else
      v-model="selected"
      :root="root"
      :first-path="firstPath"
      :tags="tagsByPath"
    />
  </div>
</template>
