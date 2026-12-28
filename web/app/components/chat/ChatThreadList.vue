<script setup lang="ts">
/** The Chat Threads that the user has in a Project, as links. */
defineProps<{
  /** Undefined while they load. */
  threads: ChatThread[] | undefined
  error: unknown
  openId: string | undefined
  hasOlder: boolean
  loadOlder: () => Promise<void>
}>()
const emit = defineEmits<{ retry: [] }>()

const projectId = useProject().value.id
</script>

<template>
  <section aria-label="Chat Threads" class="flex flex-col gap-1">
    <h2 class="px-2.5 text-xs font-medium text-muted">Recent chats</h2>
    <RequestError
      v-if="error"
      title="The Chat Threads could not load"
      :error="error"
      @retry="emit('retry')"
    />
    <div v-else-if="!threads" role="status" aria-label="Loading Chat Threads" class="space-y-2">
      <USkeleton v-for="row in 4" :key="row" class="h-12 w-full" />
    </div>
    <p
      v-else-if="threads.length === 0"
      class="flex items-center gap-2 px-2.5 py-2 text-sm text-muted"
    >
      <UIcon name="i-lucide-messages-square" class="size-4 shrink-0" />
      No chats yet
    </p>
    <nav v-else aria-label="Chat Threads">
      <ul role="list" class="space-y-0.5">
        <li v-for="thread in threads" :key="thread.id">
          <NuxtLink
            :to="chatThreadLink(projectId, thread.id)"
            :aria-current="thread.id === openId ? 'page' : undefined"
            class="block rounded-md px-2.5 py-2 hover:bg-elevated/50 aria-[current]:bg-elevated"
          >
            <span
              class="block truncate text-sm font-medium text-highlighted"
              :title="chatThreadTitle(thread)"
            >
              {{ chatThreadTitle(thread) }}
            </span>
            <span
              v-if="thread.activeTurn?.status === 'queued'"
              class="flex items-center gap-1 text-xs text-muted"
            >
              <UIcon name="i-lucide-clock" class="shrink-0" />
              <span class="truncate">Waiting</span>
            </span>
            <span
              v-else-if="thread.activeTurn"
              class="flex items-center gap-1 text-xs text-primary"
            >
              <UIcon name="i-lucide-loader-circle" class="shrink-0 animate-spin" />
              <span class="truncate">Working</span>
            </span>
            <span v-else class="block truncate text-xs text-muted">
              <NuxtTime :datetime="thread.updatedAt" relative numeric="auto" title />
            </span>
          </NuxtLink>
        </li>
      </ul>
      <UButton
        v-if="hasOlder"
        label="Load older Chat Threads"
        color="neutral"
        variant="ghost"
        block
        loading-auto
        class="mt-2"
        @click="loadOlder"
      />
    </nav>
  </section>
</template>
