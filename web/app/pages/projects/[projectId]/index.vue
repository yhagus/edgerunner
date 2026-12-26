<script setup lang="ts">
/** Opens the first section of the Project that the user may see. */
definePageMeta({
  middleware({ params }) {
    const [firstSection] = useNavigation('project').value
    if (firstSection) return navigateTo({ ...firstSection.to, params }, { replace: true })
    if (usePermissions().can('tracked_repositories:read'))
      return navigateTo(`/projects/${params.projectId}/explorer`, { replace: true })
  },
})
</script>

<template>
  <UEmpty
    variant="naked"
    icon="i-lucide-lock"
    title="Your role shows nothing in this Project"
    description="An administrator can change what your role allows."
  />
</template>
