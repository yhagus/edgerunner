<script setup lang="ts">
/** Opens the first section of the Project that the user may see. */
const { params } = useRoute()
const { can } = useProjectPermissions()
const [firstSection] = useNavigation('project').value

function firstPage() {
  if (firstSection) return { ...firstSection.to, params }
  if (can('tracked_repositories:read')) return `/projects/${params.projectId}/explorer`
  return undefined
}

const target = firstPage()
// Replaces this page in the history, so that Back does not return to it.
if (target) await navigateTo(target, { replace: true })
</script>

<template>
  <UEmpty
    v-if="!target"
    variant="naked"
    icon="i-lucide-lock"
    title="Your role shows nothing in this Project"
    description="An administrator can change what your role allows."
  />
</template>
