<script setup lang="ts">
/** Finds requirements in the library. The query of the page holds the choices. */
const props = defineProps<{ filter: RequirementFilter }>()

const { change } = useQueryChanges()

/** USelect takes no empty value. */
const anyValue = 'any'
/** The API's limit, see api/project/v1/business_requirement.proto. */
const searchLength = 200

const priorityItems = [
  { label: 'Any priority', value: anyValue },
  ...Object.entries(businessPriorities).map(([value, { label, icon }]) => ({ label, icon, value })),
]

function choosePriority(value: string) {
  void change({ priority: value === anyValue ? undefined : value })
}

const search = useSearchText(
  () => props.filter.search,
  (text) => void change({ search: text }),
)
</script>

<template>
  <div
    role="search"
    aria-label="Business Requirements"
    class="flex min-w-0 flex-wrap items-center gap-2"
  >
    <UInput
      v-model="search"
      type="search"
      icon="i-lucide-search"
      placeholder="Find a reference or title"
      aria-label="Reference or title"
      :maxlength="searchLength"
      class="w-64"
    />
    <USelect
      :model-value="filter.priority ?? anyValue"
      :items="priorityItems"
      aria-label="Business Priority"
      class="w-40"
      @update:model-value="choosePriority"
    />
  </div>
</template>
