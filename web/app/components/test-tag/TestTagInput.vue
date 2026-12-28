<script setup lang="ts">
/** Chooses the tags that tests need for a Test Run. Suggests known ones and takes any other. */
const tags = defineModel<string[]>({ required: true })

const { can } = useProjectPermissions()
const { listTags, projectId } = useScenarios()
// Without the suggestions, the user types the tags.
const { data: knownTags } = useAsyncData(`test-tag-suggestions-${projectId}`, async () =>
  can('qa_assets:read') ? listTags() : [],
)

const typed = ref('')
const suggestions = computed(() => {
  const known = (knownTags.value ?? []).map(testTagChoice)
  const others = tags.value.filter((tag) => !known.some(({ value }) => value === tag))
  return [...known, ...others.map((tag) => ({ value: tag, label: tag, description: undefined }))]
})
const offersTypedTag = computed(
  () => !suggestions.value.some(({ value }) => value === withAtSign(typed.value)),
)

function addTypedTag() {
  if (!typed.value.trim()) return
  tags.value = [...new Set([...tags.value, withAtSign(typed.value)])]
  typed.value = ''
}

/** What is typed must not get lost, unless the user is about to choose a suggestion. */
function handleFocusout({ relatedTarget }: FocusEvent) {
  const isInList = relatedTarget instanceof Element && relatedTarget.closest('[role="listbox"]')
  if (!isInList) addTypedTag()
}
</script>

<template>
  <!-- The menu emits a blur of its own whenever it closes, so this listens to the real one. -->
  <div @focusout="handleFocusout">
    <UInputMenu
      v-model="tags"
      v-model:search-term="typed"
      :items="suggestions"
      value-key="value"
      multiple
      :create-item="offersTypedTag && { when: 'always', position: 'top' }"
      :placeholder="tags.length === 0 ? '@smoke' : undefined"
      autocomplete="off"
      class="w-full"
      @create="addTypedTag"
    >
      <template #create-item-label="{ item }">Use {{ withAtSign(item) }}</template>
      <template #empty>Type a tag</template>
    </UInputMenu>
  </div>
</template>
