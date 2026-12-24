<script setup lang="ts">
/** Chooses one Test Spec, and shows its tags. */
const props = defineProps<{ path: string; name: string; tags: string[] }>()
/** Paths of all chosen ones. */
const selected = defineModel<string[]>({ required: true })

const isChosen = computed({
  get: () => selected.value.includes(props.path),
  set(isWanted) {
    const others = selected.value.filter((path) => path !== props.path)
    selected.value = isWanted ? [...others, props.path] : others
  },
})
</script>

<template>
  <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
    <UCheckbox
      v-model="isChosen"
      :label="name"
      :aria-label="path"
      :ui="{ label: 'font-mono text-xs break-all' }"
    />
    <TestTagList :tags="tags" />
  </div>
</template>
