<script setup lang="ts">
/** Where an imported requirement comes from. One written by hand shows nothing. */
defineProps<{ source: string; basis: string }>()
</script>

<template>
  <p v-if="source || basis" class="flex flex-wrap items-center gap-2 text-sm text-muted">
    <UBadge
      v-if="basis === 'inferred'"
      label="Inferred"
      icon="i-lucide-lightbulb"
      color="warning"
      variant="subtle"
    />
    <UBadge
      v-else-if="basis === 'documented'"
      label="Documented"
      color="neutral"
      variant="outline"
    />
    <span v-if="source" class="wrap-anywhere">Source: {{ source }}</span>
  </p>
</template>
