<script setup lang="ts">
/** Narrows down the Scenarios. The query of the page holds the choices. */
const props = defineProps<{ filter: ScenarioFilter }>()

const router = useRouter()
const { listTags, projectId } = useScenarios()

/** USelect takes no empty value. */
const anyValue = 'any'
/** The API's limit, see api/project/v1/scenario.proto. */
const maxTags = 20

const classificationItems = [
  { label: 'Any classification', value: anyValue },
  ...Object.entries(caseClassifications).map(([value, { label }]) => ({ label, value })),
]

const { data: tags } = useAsyncData(`test-tags-${projectId}`, () => listTags())
const tagItems = computed(() => {
  const items = (tags.value ?? []).map(({ tag, testCount }) => ({
    value: tag,
    label: tag,
    description: testCount === 1 ? '1 test' : `${testCount} tests`,
  }))
  // A link can name a tag that no Test Spec has any more.
  const unknown = chosenTags.value.filter((tag) => !items.some(({ value }) => value === tag))
  return [...items, ...unknown.map((tag) => ({ value: tag, label: tag, description: 'No tests' }))]
})
const chosenTags = computed(() => props.filter.tags ?? [])

/** Starts at the first page again. */
function change(changed: ScenarioFilter) {
  void router.replace({ query: scenarioQuery({ ...props.filter, ...changed }) })
}

const search = useSearchText(
  () => props.filter.search,
  (text) => change({ search: text }),
)

function chooseClassification(value: string) {
  change({ classification: isCaseClassification(value) ? value : undefined })
}

function chooseTags(chosen: string[]) {
  change({ tags: chosen.slice(0, maxTags) })
}
</script>

<template>
  <div role="search" aria-label="Scenarios" class="flex min-w-0 flex-wrap items-center gap-2">
    <UInput
      v-model="search"
      type="search"
      icon="i-lucide-search"
      placeholder="Find a title, case or path"
      aria-label="Text"
      :maxlength="scenarioSearchLength"
      class="w-60"
    />
    <USelect
      :model-value="filter.classification ?? anyValue"
      :items="classificationItems"
      aria-label="Classification"
      class="w-44"
      @update:model-value="chooseClassification"
    />
    <USelectMenu
      :model-value="chosenTags"
      :items="tagItems"
      value-key="value"
      multiple
      icon="i-lucide-tag"
      placeholder="Any tag"
      aria-label="Tags of the Test Specs"
      :search-input="{ placeholder: 'Find a tag' }"
      class="w-52"
      @update:model-value="chooseTags"
    />
  </div>
</template>
