<script setup lang="ts">
/**
 * The Test Runs of a Project, its Run Presets and its Scheduled Runs, with a
 * way to switch between the three lists. Forms and a single Test Run are pages
 * in `test-runs/` too and take the place of the lists.
 */
definePageMeta({
  permission: 'test_runs:read',
  navigation: { section: 'project', label: 'Test Runs', icon: 'i-lucide-play', order: 20 },
})

const historyName = 'projects-projectId-test-runs'

const route = useRoute()
const { can } = useProjectPermissions()
const { projectId } = useTestRuns()

const lists = [
  {
    label: 'History',
    icon: 'i-lucide-history',
    to: testRunsLink(projectId),
    name: historyName,
    isAllowed: true,
  },
  {
    label: 'Run Presets',
    icon: 'i-lucide-bookmark',
    to: runPresetsLink(projectId),
    name: 'projects-projectId-test-runs-presets',
    isAllowed: can('run_presets:read'),
  },
  {
    label: 'Scheduled Runs',
    icon: 'i-lucide-calendar-clock',
    to: scheduledRunsLink(projectId),
    name: 'projects-projectId-test-runs-schedules',
    isAllowed: can('scheduled_runs:read'),
  },
].filter(({ isAllowed }) => isAllowed)

const isListOpen = computed(() => lists.some(({ name }) => name === route.name))
</script>

<template>
  <div v-if="isListOpen" class="space-y-4">
    <nav aria-label="Test Runs" class="flex flex-wrap gap-1">
      <UButton
        v-for="{ label, icon, to, name } in lists"
        :key="name"
        :label="label"
        :icon="icon"
        :to="to"
        :active="name === route.name"
        :aria-current="name === route.name ? 'page' : undefined"
        color="neutral"
        variant="ghost"
        active-variant="soft"
      />
    </nav>
    <TestRunHistory v-if="route.name === historyName" />
    <NuxtPage v-else />
  </div>
  <NuxtPage v-else />
</template>
