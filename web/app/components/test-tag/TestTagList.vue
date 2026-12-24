<script setup lang="ts">
/** The tags of the tests in a Test Spec. */
defineProps<{ tags: string[] }>()
</script>

<template>
  <span v-if="tags.length > 0" class="inline-flex flex-wrap gap-1">
    <UBadge
      v-for="tag in tags"
      :key="tag"
      :label="tag"
      color="neutral"
      variant="outline"
      size="sm"
    />
  </span>
</template>
