<script setup lang="ts">
/** The Test Specs that match a filter, each with a checkbox. */
defineProps<{ testSpecs: IndexedTestSpec[] }>()
const selected = defineModel<string[]>({ required: true })
</script>

<template>
  <p v-if="testSpecs.length === 0" class="text-sm text-muted">No Test Spec matches</p>
  <ul v-else role="list" aria-label="Matching Test Specs" class="space-y-1">
    <li v-for="{ path, tags } in testSpecs" :key="path" class="py-1">
      <TestSpecCheckbox v-model="selected" :path="path" :name="path" :tags="tags" />
    </li>
  </ul>
</template>
