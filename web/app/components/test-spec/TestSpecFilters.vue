<script setup lang="ts">
/** Narrows down a list of Test Specs. */
const filter = defineModel<TestSpecFilter>({ required: true })

/** USelect takes no empty value. */
const anyValue = 'any'
const kindItems = [
  { label: 'Any kind', value: anyValue },
  ...Object.entries(testSpecKinds).map(([value, kind]) => ({ ...kind, value })),
]

const tags = computed({
  get: () => filter.value.tags ?? [],
  set: (chosen) => (filter.value = { ...filter.value, tags: chosen }),
})
const search = useSearchText(
  () => filter.value.search,
  (text) => (filter.value = { ...filter.value, search: text }),
)

function chooseKind(value: string) {
  filter.value = { ...filter.value, kind: isTestSpecKind(value) ? value : undefined }
}
</script>

<template>
  <div role="search" aria-label="Test Specs" class="flex min-w-0 flex-wrap items-center gap-2">
    <UInput
      v-model="search"
      type="search"
      icon="i-lucide-search"
      placeholder="Find a path or test"
      aria-label="Text"
      :maxlength="testSpecSearchLength"
      class="w-60"
    />
    <USelect
      :model-value="filter.kind ?? anyValue"
      :items="kindItems"
      aria-label="Kind"
      class="w-32"
      @update:model-value="chooseKind"
    />
    <TestTagFilter v-model="tags" />
  </div>
</template>
