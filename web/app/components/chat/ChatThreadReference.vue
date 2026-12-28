<script setup lang="ts">
/**
 * Links to the Chat Thread that something shared came from. The API names it
 * only to its creator, so without an ID show nothing in its place.
 */
defineProps<{ threadId: string }>()

const projectId = useProject().value.id
</script>

<template>
  <span>
    in
    <NuxtLink
      :to="chatThreadLink(projectId, threadId)"
      :title="threadId"
      class="text-primary hover:underline"
      >Chat Thread <code>{{ threadId.slice(-8) }}</code></NuxtLink
    >
  </span>
</template>
