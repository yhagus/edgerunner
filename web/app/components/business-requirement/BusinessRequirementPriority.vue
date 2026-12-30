<script setup lang="ts">
/** Shows the Business Priority of a requirement, in other words if given. */
const props = defineProps<{ priority: string; label?: string }>()

const badge = computed(() =>
  isBusinessPriority(props.priority) ? businessPriorities[props.priority] : undefined,
)
</script>

<template>
  <UBadge v-if="badge" v-bind="badge" :label="label ?? badge.label" variant="subtle" />
</template>
