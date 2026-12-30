<script setup lang="ts">
/** Shows whether the scope of a review is agreed, or the review completed. */
const props = defineProps<{ status: string; completedAt?: string | null }>()

const badge = computed(() => {
  if (props.completedAt) return { label: 'Completed', color: 'neutral' as const }
  return props.status === 'confirmed'
    ? { label: 'Scope confirmed', color: 'success' as const }
    : { label: 'Draft', color: 'warning' as const }
})
</script>

<template>
  <UBadge :label="badge.label" :color="badge.color" variant="subtle" />
</template>
