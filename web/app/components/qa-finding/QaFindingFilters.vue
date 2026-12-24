<script setup lang="ts">
import { refDebounced } from '@vueuse/core'

/** Narrows down the list of QA Findings. The query of the page holds the choices. */
const props = defineProps<{ filter: QaFindingFilter }>()

const route = useRoute()
const router = useRouter()

/** USelect takes no empty value. */
const anyValue = 'any'
const searchDelayMilliseconds = 250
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

const search = ref(props.filter.search ?? '')
const settledSearch = refDebounced(search, searchDelayMilliseconds)
/** What the address has because of this field. */
let chosenSearch = search.value

watch(settledSearch, (text) => {
  const wanted = text.trim()
  if (wanted === chosenSearch) return
  chosenSearch = wanted
  choose('search', wanted || undefined)
})
// The way back, or "Show all QA Findings", changes the address by itself.
watch(
  () => props.filter.search ?? '',
  (text) => {
    if (text === chosenSearch) return
    chosenSearch = text
    search.value = text
  },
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
