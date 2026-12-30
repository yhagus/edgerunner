<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui'
import { apiErrorOf } from '~/api/api-error'
import type { ChatTakeoverEvent } from '~/utils/chat-event'

/** An open Chat Thread of the user: its turns, live, and the next prompt if their role allows it. */
const props = defineProps<{ threadId: string; browserView: AgentBrowserView }>()
const runsOpen = defineModel<boolean>('runsOpen', { required: true })
const emit = defineEmits<{
  changed: [thread: ChatThread]
  /** The agent may have opened or closed its browser. */
  browserChanged: []
  /** Control of its browser changed. Undefined when events that tell so may be missing. */
  takeover: [event: ChatTakeoverEvent | undefined]
  deleted: []
}>()

const { can } = useProjectPermissions()
const toast = useToast()
const { deleteThread, projectId } = useChatThreads()
const {
  thread,
  turns,
  activeTurn,
  hasOlderTurns,
  error,
  isDeleted,
  streamStatus,
  load,
  loadOlderTurns,
  send,
  cancel,
  rename,
} = useChatConversation(props.threadId, {
  onBrowserChange: () => emit('browserChanged'),
  onTakeover: (event) => emit('takeover', event),
})

watch(thread, (changed) => changed && emit('changed', changed))
watch(isDeleted, () => emit('deleted'))

const isGone = computed(() => isDeleted.value || apiErrorOf(error.value)?.status === 404)
const title = computed(() => (thread.value ? chatThreadTitle(thread.value) : 'Chat Thread'))
const mayPrompt = computed(() => can('chat_threads:prompt'))

const renameOpen = ref(false)
const deletionOpen = ref(false)

const actions = computed(() => {
  const items: DropdownMenuItem[] = []
  if (can('chat_threads:update')) {
    items.push({
      label: 'Rename',
      icon: 'i-lucide-pencil',
      onSelect: () => (renameOpen.value = true),
    })
  }
  if (can('chat_threads:delete')) {
    items.push({
      label: 'Delete',
      icon: 'i-lucide-trash-2',
      color: 'error',
      onSelect: () => (deletionOpen.value = true),
    })
  }
  return items
})

async function deleteOpenThread() {
  await deleteThread(props.threadId)
  toast.add({ title: `Deleted ${title.value}`, color: 'success' })
  emit('deleted')
  await navigateTo(`/projects/${projectId}/chat`)
}
</script>

<template>
  <section :aria-label="title" class="flex min-h-0 flex-col gap-3">
    <header class="flex shrink-0 items-center gap-2">
      <h2 class="min-w-0 flex-1 truncate font-semibold text-highlighted" :title="title">
        {{ title }}
      </h2>
      <p
        v-if="streamStatus === 'reconnecting'"
        role="status"
        class="flex items-center gap-1 text-xs text-muted"
      >
        <UIcon name="i-lucide-wifi-off" class="shrink-0" /> Reconnecting…
      </p>
      <UButton
        v-if="thread && !isGone && can('test_runs:read')"
        label="Test Runs"
        icon="i-lucide-history"
        color="neutral"
        :variant="runsOpen ? 'soft' : 'ghost'"
        :aria-expanded="runsOpen"
        @click="runsOpen = !runsOpen"
      />
      <UDropdownMenu
        v-if="thread && !isGone && actions.length > 0"
        :items="actions"
        :content="{ align: 'end' }"
      >
        <UButton
          icon="i-lucide-ellipsis"
          color="neutral"
          variant="ghost"
          aria-label="Actions for this Chat Thread"
        />
      </UDropdownMenu>
    </header>

    <UEmpty
      v-if="isGone"
      role="alert"
      variant="naked"
      icon="i-lucide-message-square-off"
      title="This Chat Thread no longer exists"
      description="It was deleted with all of its turns, or it is not one of yours. QA Assets that the agent changed are still there."
      :actions="[
        {
          label: 'All Chat Threads',
          color: 'neutral',
          variant: 'outline',
          to: `/projects/${projectId}/chat`,
        },
      ]"
    />
    <RequestError
      v-else-if="error"
      title="The Chat Thread could not load"
      :error="error"
      @retry="load()"
    />
    <div
      v-else-if="!thread"
      role="status"
      aria-label="Loading the Chat Thread"
      class="mx-auto w-full max-w-3xl space-y-3"
    >
      <USkeleton class="h-16 w-full" />
      <USkeleton class="h-40 w-full" />
    </div>
    <template v-else>
      <ChatTranscript
        :turns="turns"
        :has-older="hasOlderTurns"
        :load-older="loadOlderTurns"
        :browser-view="browserView"
      />
      <UAlert
        v-if="streamStatus === 'refused'"
        role="alert"
        color="warning"
        variant="subtle"
        title="This page no longer updates by itself"
        description="Your access may have changed. Reload the page to see what is new."
        class="mx-auto w-full max-w-3xl shrink-0"
      />
      <ChatActiveTurn v-if="activeTurn" :key="activeTurn.id" :turn="activeTurn" :cancel="cancel" />
      <ChatAcceptanceFocus :thread-id="threadId" :is-busy="activeTurn !== undefined" />
      <ChatComposer
        v-if="mayPrompt"
        :thread="thread"
        :turns="turns"
        :is-busy="activeTurn !== undefined"
        :send="send"
      />
      <p v-else class="mx-auto w-full max-w-3xl shrink-0 text-sm text-muted">
        You can read this Chat Thread and watch it live. Your role does not allow sending prompts.
      </p>
    </template>

    <ChatThreadRename v-model:open="renameOpen" :title="thread?.title ?? ''" :rename="rename" />
    <ConfirmModal
      v-model:open="deletionOpen"
      :title="`Delete ${title}?`"
      description="All of its prompts and answers are deleted, and nobody can bring them back. QA Assets that the agent changed stay."
      confirm-label="Delete Chat Thread"
      :error-messages="chatErrors"
      :action="deleteOpenThread"
    />
  </section>
</template>
