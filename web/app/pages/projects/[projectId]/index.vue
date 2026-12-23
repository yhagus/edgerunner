<script setup lang="ts">
/** Opens the first tab of the Project that the user may see. */
definePageMeta({
  middleware({ params }) {
    const [firstTab] = useNavigation('project').value
    if (firstTab) return navigateTo({ ...firstTab.to, params }, { replace: true })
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
