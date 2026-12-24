<script setup lang="ts">
/**
 * Lists the Test Runs of a Project. The launch form, one run and its Test
 * Artifacts are pages in `test-runs/`, which take the place of the list.
 */
definePageMeta({
  permission: 'test_runs:read',
  navigation: { section: 'project', label: 'Test Runs', icon: 'i-lucide-play', order: 20 },
})

const route = useRoute()
const isListOpen = computed(() => route.name === 'projects-projectId-test-runs')
</script>

<template>
  <TestRunHistory v-if="isListOpen" />
  <NuxtPage v-else />
</template>
