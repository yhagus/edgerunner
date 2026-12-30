<script setup lang="ts">
/** Shows the Business Priority of a requirement. */
const props = defineProps<{ priority: string }>()

const badge = computed(() =>
  isBusinessPriority(props.priority) ? businessPriorities[props.priority] : undefined,
)
</script>

<template>
  <UBadge v-if="badge" v-bind="badge" variant="subtle" />
</template>
