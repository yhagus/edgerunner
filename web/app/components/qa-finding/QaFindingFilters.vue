<script setup lang="ts">
/** Narrows down the list of QA Findings. The query of the page holds the choices. */
const props = defineProps<{ filter: QaFindingFilter }>()

const route = useRoute()
const router = useRouter()

/** USelect takes no empty value. */
const anyValue = 'any'
/** The API's limit, see api/project/v1/qa_finding.proto. */
const searchLength = 200

const severityItems = [
  { label: 'Any severity', value: anyValue },
  ...Object.entries(qaFindingSeverities).map(([value, { label, icon }]) => ({
    label,
    icon,
    value,
  })),
]
const statusItems = [
  { label: 'Any status', value: anyValue },
  ...Object.entries(qaFindingStatuses).map(([value, { label, icon }]) => ({ label, icon, value })),
]

function choose(name: 'severity' | 'status' | 'search', value: string | undefined) {
  const { page: _firstPageAgain, ...query } = route.query
  void router.replace({ query: { ...query, [name]: value } })
}

function chooseItem(name: 'severity' | 'status', value: string) {
  choose(name, value === anyValue ? undefined : value)
}

const search = useSearchText(
  () => props.filter.search,
  (text) => choose('search', text),
)
</script>

<template>
  <div role="search" aria-label="QA Findings" class="flex min-w-0 flex-wrap items-center gap-2">
    <UInput
      v-model="search"
      type="search"
      icon="i-lucide-search"
      placeholder="Find a title"
      aria-label="Title"
      :maxlength="searchLength"
      class="w-56"
    />
    <USelect
      :model-value="filter.severity ?? anyValue"
      :items="severityItems"
      aria-label="Severity"
      class="w-36"
      @update:model-value="(value) => chooseItem('severity', value)"
    />
    <USelect
      :model-value="filter.status ?? anyValue"
      :items="statusItems"
      aria-label="Status"
      class="w-36"
      @update:model-value="(value) => chooseItem('status', value)"
    />
  </div>
</template>
