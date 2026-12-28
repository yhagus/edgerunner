<script setup lang="ts">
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
const { can } = useProjectPermissions()
const mayStart = computed(() => can('chat_threads:create') && can('chat_threads:prompt'))
const { profile } = useSession()
const hour = new Date().getHours()
const greeting = hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening'
const firstName = computed(() => profile.value?.name.trim().split(/\s+/)[0])

const openId = computed(() => {
  const { threadId } = route.params
  return threadId ? String(threadId) : undefined
})

const { threads, updateThread, removeThread } = useChatThreadList()
</script>

<template>
  <div v-if="openId" class="flex min-h-0 flex-1 overflow-y-auto px-3 pb-4 sm:px-5 sm:pb-6">
    <NuxtPage :key="openId" @changed="updateThread" @deleted="removeThread" />
  </div>
  <div
    v-else-if="mayStart"
    class="@container flex min-h-0 flex-1 flex-col overflow-y-auto px-4 pt-6 pb-20"
  >
    <div class="mx-auto my-auto w-full max-w-2xl">
      <h2
        class="mb-6 flex flex-col items-center justify-center gap-3 text-center font-serif text-3xl text-balance text-highlighted @md:flex-row @xl:text-4xl"
      >
        <UIcon name="i-lucide-orbit" class="size-8 shrink-0 text-primary" />
        <span class="wrap-anywhere">{{ greeting }}{{ firstName ? `, ${firstName}` : '' }}</span>
      </h2>
      <ChatComposer :turns="[]" :is-busy="false" @created="updateThread" />
      <p class="mt-3 flex items-center justify-center gap-1.5 text-xs text-muted">
        <UIcon name="i-lucide-lock" /> Only you can see your chats
      </p>
    </div>
  </div>
  <UEmpty
    v-else
    variant="naked"
    class="flex-1"
    icon="i-lucide-messages-square"
    :title="threads?.length === 0 ? 'No Chat Threads yet' : 'Open a project chat'"
    :description="
      threads?.length === 0
        ? 'Your access to this Project does not allow starting one.'
        : 'Choose one of your chats from the sidebar to read it.'
    "
  />
</template>
