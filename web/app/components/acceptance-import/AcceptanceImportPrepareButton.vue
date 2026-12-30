<script setup lang="ts">
/** Starts the guided preparation, for those who may have the agent do it. */
const projectId = useProject().value.id
const { can } = useProjectPermissions()
const mayPrepare = computed(
  () => can('user_acceptance:create') && can('chat_threads:create') && can('chat_threads:prompt'),
)
</script>

<template>
  <UButton
    v-if="mayPrepare"
    label="Prepare acceptance review"
    icon="i-lucide-sparkles"
    color="neutral"
    variant="outline"
    :to="`${importsLink(projectId)}/new`"
  />
</template>
