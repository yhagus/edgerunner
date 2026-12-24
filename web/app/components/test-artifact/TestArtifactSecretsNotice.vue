<script setup lang="ts">
/** Warns about what the platform cannot remove from Test Artifacts. */
</script>

<template>
  <p class="flex items-start gap-2 text-sm text-muted">
    <UIcon name="i-lucide-eye" class="mt-0.5 size-4 shrink-0 text-warning" />
    <span>
      Screenshots and videos can show Environment Secrets, also inside traces and reports: they
      record what was on the page. The platform removes secret values from text only.
    </span>
  </p>
</template>
