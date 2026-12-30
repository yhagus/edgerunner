<script setup lang="ts">
/** Words a status of the API as a badge, from the labels for its kind. */
const props = defineProps<{
  labels: Record<
    string,
    { label: string; color: 'success' | 'error' | 'warning' | 'info' | 'neutral' }
  >
  value: string
}>()

const badge = computed(() => props.labels[props.value])
</script>

<template>
  <UBadge :label="badge?.label ?? value" :color="badge?.color ?? 'neutral'" variant="subtle" />
</template>
