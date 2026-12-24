<script setup lang="ts">
/** Names the Chat Thread whose agent turn made a commit. */
defineProps<{ threadId: string }>()

// Chat Threads have no page yet. Link to it from here once there is one.
</script>

<template>
  <span> in Chat Thread <code :title="threadId">{{ threadId.slice(-8) }}</code> </span>
</template>
