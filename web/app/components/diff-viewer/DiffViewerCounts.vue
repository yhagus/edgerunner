<script setup lang="ts">
defineProps<{ additions: number; deletions: number }>()
</script>

<template>
  <p class="flex shrink-0 gap-2 font-mono text-xs tabular-nums">
    <span class="text-success" :aria-label="`${additions} lines added`">+{{ additions }}</span>
    <span class="text-error" :aria-label="`${deletions} lines deleted`">−{{ deletions }}</span>
  </p>
</template>
