<script setup lang="ts">
/**
 * The tabs of an open Project: every page that declares
 * `navigation: { section: 'project', ... }`. Goes into the `toolbar` slot of
 * the AppPage in `pages/projects/[projectId].vue`.
 */
const tabs = useNavigation('project')
</script>

<template>
  <UDashboardToolbar v-if="tabs.length > 0" :ui="{ root: 'min-h-10 py-0' }">
    <nav aria-label="Project">
      <UNavigationMenu :items="tabs" highlight class="-mx-2.5" />
    </nav>
  </UDashboardToolbar>
</template>
