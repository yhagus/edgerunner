<script setup lang="ts">
import { useIntervalFn } from '@vueuse/core'

/**
 * The caller's Acceptance Imports, newest first. With `?thread=` only those of
 * one Chat Thread, which are read again while the agent works in it.
 */
const pageSize = 20
const refreshMilliseconds = 2_000

const route = useRoute()
const { projectId, listImports } = useAcceptanceImports()
const { readThread } = useChatThreads()

const page = computed(() => queryPage(route.query))
const threadId = computed(() =>
  typeof route.query.thread === 'string' ? route.query.thread : undefined,
)

const { data, error, refresh } = useAsyncData(
  `acceptance-imports-${projectId}`,
  async () => {
    // The thread first: what it proposed before it stopped is then in the list.
    const thread = threadId.value ? await readThread(threadId.value) : undefined
    const imports = await listImports({
      page: page.value,
      limit: pageSize,
      chatThreadId: threadId.value,
    })
    return { ...imports, isWorking: Boolean(thread?.activeTurn) }
  },
  { watch: [page, threadId] },
)

const { pause, resume } = useIntervalFn(() => void refresh(), refreshMilliseconds, {
  immediate: false,
})
watch(
  () => data.value?.isWorking,
  (isWorking) => (isWorking ? resume() : pause()),
  { immediate: true },
)
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <div class="flex flex-wrap justify-end gap-2">
      <AcceptanceImportPrepareButton />
    </div>

    <UAlert
      v-if="data?.isWorking"
      role="status"
      color="info"
      variant="subtle"
      icon="i-lucide-loader"
      title="The agent is reading your material"
      description="Suggestions appear here as it records them."
    />
    <UButton
      v-if="threadId"
      :to="chatThreadLink(projectId, threadId)"
      label="Open Chat Thread"
      icon="i-lucide-message-square"
      color="neutral"
      variant="link"
      class="-ml-2.5"
    />

    <RequestError
      v-if="error"
      title="The suggestions could not load"
      :error="error"
      @retry="refresh()"
    />
    <p v-else-if="!data" role="status">Loading suggestions…</p>
    <template v-else>
      <UEmpty
        v-if="data.items.length === 0 && !data.isWorking"
        variant="naked"
        icon="i-lucide-sparkles"
        title="No suggestions"
        :description="
          threadId
            ? 'The agent proposed nothing. The Chat Thread says why.'
            : 'Prepare an acceptance review to have the agent suggest requirements from your documents.'
        "
      />
      <ul v-else aria-label="Prepared suggestions" class="space-y-2">
        <li
          v-for="one in data.items"
          :key="one.id"
          class="flex flex-wrap items-center justify-between gap-2 rounded-md border border-default px-3 py-2 text-sm"
        >
          <span>
            <NuxtTime :datetime="one.createdAt" date-style="medium" time-style="short" />:
            {{ one.pendingCount }} pending, {{ one.appliedCount }} added,
            {{ one.rejectedCount }} rejected
          </span>
          <UButton
            :to="importLink(projectId, one.id)"
            label="Review suggestions"
            color="neutral"
            variant="outline"
          />
        </li>
      </ul>
      <UPagination
        v-if="data.total > pageSize"
        :page="page"
        :total="data.total"
        :items-per-page="pageSize"
        :to="(target) => ({ query: { ...route.query, page: target } })"
      />
    </template>
  </div>
</template>
