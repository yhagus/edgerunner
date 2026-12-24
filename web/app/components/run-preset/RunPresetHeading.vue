<script setup lang="ts">
/** The top of the forms of a Run Preset. */
defineProps<{ title: string; note?: string }>()

const projectId = useProject().value.id
</script>

<template>
  <header>
    <UButton
      :to="runPresetsLink(projectId)"
      label="All Run Presets"
      icon="i-lucide-arrow-left"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />
    <h2 class="mt-3 text-lg font-semibold wrap-anywhere text-highlighted">{{ title }}</h2>
    <p class="text-sm text-muted">
      Each launch tests the latest Test Specs, and records the branches that the Target Environment
      maps then. {{ note }}
    </p>
  </header>
</template>
