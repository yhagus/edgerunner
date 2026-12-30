<script setup lang="ts">
/** Shows whether the scope of a review is agreed. */
defineProps<{ status: string }>()
</script>

<template>
  <UBadge
    :label="status === 'confirmed' ? 'Scope confirmed' : 'Draft'"
    :color="status === 'confirmed' ? 'success' : 'warning'"
    variant="subtle"
  />
</template>
