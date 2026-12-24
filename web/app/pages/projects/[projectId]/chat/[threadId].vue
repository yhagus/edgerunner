<script setup lang="ts">
/** One Chat Thread, with the agent's browser beside or above the conversation. */
definePageMeta({ permission: 'chat_threads:read' })
const emit = defineEmits<{ changed: [thread: ChatThread]; deleted: [threadId: string] }>()

// Another thread renders this page anew, so its ID is fixed.
const threadId = String(useRoute().params.threadId)

const { browser, refresh: refreshBrowser } = useAgentBrowser(threadId)
const isBrowserShown = ref(true)
const browserView = computed((): AgentBrowserView => {
  if (!browser.value) return 'none'
  return isBrowserShown.value ? 'shown' : 'hidden'
})
</script>

<template>
  <div class="@container flex min-h-0 min-w-0 flex-1">
    <div
      class="flex min-h-0 min-w-0 flex-1 flex-col gap-4"
      :class="{ '@2xl:flex-row': browserView === 'shown' }"
    >
      <ChatConversation
        :thread-id="threadId"
        :browser-view="browserView"
        class="min-w-0 flex-1"
        :class="{ 'min-h-96 @2xl:min-h-0': browserView === 'shown' }"
        @changed="(thread) => emit('changed', thread)"
        @browser-changed="refreshBrowser()"
        @deleted="emit('deleted', threadId)"
      />
      <!-- Above the conversation, where it is narrow, so that the prompt stays in its place. -->
      <ChatBrowserPreview
        v-if="browser"
        :key="browser.id"
        v-model:shown="isBrowserShown"
        :run="browser"
        class="order-first mx-auto w-full max-w-3xl shrink-0 [--live-preview-max-height:20dvh]"
        :class="{
          '@2xl:order-none @2xl:mx-0 @2xl:w-2/5 @5xl:w-9/20 @2xl:[--live-preview-max-height:70dvh]':
            isBrowserShown,
        }"
      />
    </div>
  </div>
</template>
