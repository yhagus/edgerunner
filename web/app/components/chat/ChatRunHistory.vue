<script setup lang="ts">
import { useTimeoutPoll } from '@vueuse/core'

const props = defineProps<{ threadId: string }>()
defineEmits<{ close: [] }>()
const { listRuns, projectId } = useTestRuns()
const selected = ref<string>()
const { data, error, refresh } = useAsyncData(`chat-runs-${props.threadId}`, () =>
  listRuns({ chatThreadId: props.threadId, page: 1, limit: 10 }),
)
const expanded = computed(() => selected.value ?? data.value?.items[0]?.id)
const { pause, resume } = useTimeoutPoll(refresh, 5000, { immediate: false })
watch(
  () => data.value?.items.some(isActiveTestRun),
  (active) => (active ? resume() : pause()),
  { immediate: true },
)
defineExpose({ refresh })
</script>

<template>
  <aside aria-label="Test Runs in this chat" class="px-1">
    <header class="flex items-center gap-2 border-b border-default py-2">
      <h3 class="flex-1 text-sm font-semibold text-highlighted">Runs in this chat</h3>
      <UButton
        label="View all"
        color="neutral"
        variant="ghost"
        size="sm"
        :to="testRunsLink(projectId, { chatThreadId: threadId })"
      />
      <UButton
        aria-label="Close run history"
        icon="i-lucide-x"
        color="neutral"
        variant="ghost"
        @click="$emit('close')"
      />
    </header>
    <RequestError v-if="error" title="Could not load Test Runs" :error="error" @retry="refresh()" />
    <p v-else-if="!data" role="status" class="py-4 text-sm text-muted">Loading Test Runs…</p>
    <p v-else-if="!data.items.length" class="py-4 text-sm text-muted">
      No Test Runs in this chat yet.
    </p>
    <ul v-else class="divide-y divide-default">
      <li v-for="run in data.items" :key="run.id">
        <button
          type="button"
          class="flex w-full cursor-pointer items-center gap-2 rounded-md px-1 py-3 text-left text-sm hover:bg-elevated"
          :aria-expanded="expanded === run.id"
          @click="selected = expanded === run.id ? '' : run.id"
        >
          <UIcon
            :name="expanded === run.id ? 'i-lucide-chevron-down' : 'i-lucide-chevron-right'"
            class="size-4 shrink-0 text-muted"
          />
          <span class="min-w-0 flex-1">
            <span class="block wrap-anywhere font-medium text-highlighted">{{
              run.mode === 'exploratory' ? 'Browser exploration' : testRunSelection(run)
            }}</span>
            <span class="block truncate text-xs text-muted"
              >{{ run.environment.name }} ·
              <NuxtTime :datetime="run.createdAt" date-style="medium" time-style="short"
            /></span>
          </span>
          <TestRunStatusBadge :run="run" />
        </button>
        <ChatRunActions v-if="expanded === run.id" :run="run" />
      </li>
    </ul>
  </aside>
</template>
