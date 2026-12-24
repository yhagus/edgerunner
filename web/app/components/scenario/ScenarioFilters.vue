<script setup lang="ts">
/** Narrows down the Scenarios. The query of the page holds the choices. */
const props = defineProps<{ filter: ScenarioFilter }>()

const router = useRouter()

/** USelect takes no empty value. */
const anyValue = 'any'

const classificationItems = [
  { label: 'Any classification', value: anyValue },
  ...Object.entries(caseClassifications).map(([value, { label }]) => ({ label, value })),
]

/** Starts at the first page again. */
function change(changed: ScenarioFilter) {
  void router.replace({ query: scenarioQuery({ ...props.filter, ...changed }) })
}

const tags = computed({
  get: () => props.filter.tags ?? [],
  set: (chosen) => change({ tags: chosen }),
})
const search = useSearchText(
  () => props.filter.search,
  (text) => change({ search: text }),
)

function chooseClassification(value: string) {
  change({ classification: isCaseClassification(value) ? value : undefined })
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
    <TestTagFilter v-model="tags" />
  </div>
</template>
