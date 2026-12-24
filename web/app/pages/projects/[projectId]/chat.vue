<script setup lang="ts">
/** Lists the Chat Threads of a Project beside the open one, which is a page in `chat/`. */
definePageMeta({
  permission: 'chat_threads:read',
  navigation: {
    section: 'project',
    label: 'Chat',
    icon: 'i-lucide-messages-square',
    order: 10,
  },
})

const route = useRoute()
const { can } = usePermissions()
const projectId = useProject().value.id

const openId = computed(() => {
  const { threadId } = route.params
  return threadId ? String(threadId) : undefined
})

const { threads, nextPageToken, error, refresh, loadOlder, updateThread, removeThread } =
  useChatThreadList()

const formOpen = ref(false)

async function handleCreated(thread: ChatThread) {
  updateThread(thread)
  await navigateTo(chatThreadLink(projectId, thread.id))
}
</script>

<template>
  <div class="flex min-h-0 flex-1 gap-4">
    <ChatThreadList
      :threads="threads"
      :error="error"
      :open-id="openId"
      :has-older="Boolean(nextPageToken)"
      :load-older="loadOlder"
      class="w-full lg:w-64 lg:flex-none"
      :class="{ 'max-lg:hidden': openId }"
      @create="formOpen = true"
      @retry="refresh()"
    />
    <NuxtPage v-if="openId" :key="openId" @changed="updateThread" @deleted="removeThread" />
    <UEmpty
      v-else
      class="flex-1 max-lg:hidden"
      variant="naked"
      icon="i-lucide-messages-square"
      title="No Chat Thread is open"
      :description="
        can('chat_threads:create')
          ? 'Open one to read it and go on with it, or start a new one.'
          : 'Open one to read it and to watch the agent work.'
      "
    />
    <ChatThreadForm v-model:open="formOpen" @created="handleCreated" />
  </div>
</template>
