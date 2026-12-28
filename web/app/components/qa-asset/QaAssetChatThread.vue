<script setup lang="ts">
/** Links to the Chat Thread whose agent turn made a commit. */
defineProps<{ threadId: string }>()

const { can } = useProjectPermissions()
const projectId = useProject().value.id
</script>

<template>
  <span>
    in
    <NuxtLink
      v-if="can('chat_threads:read')"
      :to="chatThreadLink(projectId, threadId)"
      :title="threadId"
      class="text-primary hover:underline"
      >Chat Thread <code>{{ threadId.slice(-8) }}</code></NuxtLink
    >
    <template v-else>
      Chat Thread <code :title="threadId">{{ threadId.slice(-8) }}</code>
    </template>
  </span>
</template>
