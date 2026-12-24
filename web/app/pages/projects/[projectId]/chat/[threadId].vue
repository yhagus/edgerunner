<script setup lang="ts">
/** One Chat Thread. Its live browser preview goes beside the conversation. */
definePageMeta({ permission: 'chat_threads:read' })
const emit = defineEmits<{ changed: [thread: ChatThread]; deleted: [threadId: string] }>()

// Another thread renders this page anew, so its ID is fixed.
const threadId = String(useRoute().params.threadId)
</script>

<template>
  <div class="flex min-h-0 min-w-0 flex-1 gap-4">
    <ChatConversation
      :thread-id="threadId"
      class="min-w-0 flex-1"
      @changed="(thread) => emit('changed', thread)"
      @deleted="emit('deleted', threadId)"
    />
  </div>
</template>
