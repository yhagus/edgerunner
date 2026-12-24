<script setup lang="ts">
/** Chooses tags to narrow a list down to. */
const chosen = defineModel<string[]>({ required: true })

const { listTags, projectId } = useScenarios()
const { data: tags } = useAsyncData(`test-tags-${projectId}`, () => listTags())

const items = computed(() => {
  const known = (tags.value ?? []).map(testTagChoice)
  // A link can name a tag that no Test Spec has any more.
  const unknown = chosen.value.filter((tag) => !known.some(({ value }) => value === tag))
  return [...known, ...unknown.map((tag) => testTagChoice({ tag, testCount: 0 }))]
})
</script>

<template>
  <USelectMenu
    :model-value="chosen"
    :items="items"
    value-key="value"
    multiple
    icon="i-lucide-tag"
    placeholder="Any tag"
    aria-label="Tags of the Test Specs"
    :search-input="{ placeholder: 'Find a tag' }"
    class="w-52"
    @update:model-value="(tags: string[]) => (chosen = tags.slice(0, maxFilterTags))"
  />
</template>
