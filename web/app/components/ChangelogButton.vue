<script setup lang="ts">
const open = ref(false)
</script>

<template>
  <UModal
    v-model:open="open"
    title="Latest release"
    :ui="{ content: 'max-w-2xl', footer: 'justify-end' }"
  >
    <UButton
      icon="i-lucide-history"
      aria-label="Changelog"
      title="Changelog"
      color="neutral"
      variant="ghost"
    />
    <template #body>
      <LazyReleaseNotes preview />
    </template>
    <template #footer>
      <UButton
        to="/changelog"
        label="View all releases"
        trailing-icon="i-lucide-arrow-right"
        @click="open = false"
      />
    </template>
  </UModal>
</template>
