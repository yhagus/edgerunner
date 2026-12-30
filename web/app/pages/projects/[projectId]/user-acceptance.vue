<script setup lang="ts">
/** The section of User Acceptance. Its pages are in `user-acceptance/`. */
definePageMeta({
  permission: 'user_acceptance:read',
  navigation: {
    section: 'project',
    label: 'User Acceptance',
    icon: 'i-lucide-clipboard-check',
    order: 50,
  },
  // Acceptance Reviews are where the section starts.
  redirect: (to) => `${to.path.replace(/\/$/, '')}/reviews`,
})

const projectId = useProject().value.id
const { can } = useProjectPermissions()
const sections = [
  { label: 'Overview', icon: 'i-lucide-chart-column', to: overviewLink(projectId) },
  { label: 'Reviews', icon: 'i-lucide-list-checks', to: reviewsLink(projectId) },
  { label: 'Requirement library', icon: 'i-lucide-library', to: requirementsLink(projectId) },
  { label: 'Reports', icon: 'i-lucide-file-text', to: reportsLink(projectId) },
  { label: 'Commitments', icon: 'i-lucide-handshake', to: commitmentsLink(projectId) },
  ...(can('user_acceptance:create')
    ? [{ label: 'Suggestions', icon: 'i-lucide-sparkles', to: importsLink(projectId) }]
    : []),
]
</script>

<template>
  <div class="space-y-4">
    <UNavigationMenu
      :items="sections"
      aria-label="User Acceptance"
      highlight
      :ui="{ root: 'flex-wrap', list: 'flex-wrap' }"
    />
    <NuxtPage />
  </div>
</template>
