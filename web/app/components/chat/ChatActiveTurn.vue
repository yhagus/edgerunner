<script setup lang="ts">
import { describeError } from '~/api/api-error'

/** Names who keeps the agent busy, and lets users who may prompt cancel the turn. */
const props = defineProps<{ turn: ChatTurn; cancel: (turnId: string) => Promise<void> }>()

const { can } = useProjectPermissions()
const toast = useToast()
/** Stays set until the turn is over, which can take some seconds. */
const isCancelling = ref(false)

async function handleCancel() {
  isCancelling.value = true
  try {
    await props.cancel(props.turn.id)
  } catch (error) {
    isCancelling.value = false
    toast.add({ title: describeError(error, chatErrors), color: 'error' })
  }
}

const isQueued = computed(() => props.turn.status === 'queued')
</script>

<template>
  <div
    class="mx-auto flex w-full max-w-3xl shrink-0 items-center gap-2 rounded-md bg-elevated px-3 py-1.5 text-sm"
  >
    <UIcon v-if="isQueued" name="i-lucide-clock" class="shrink-0 text-muted" />
    <UIcon v-else name="i-lucide-loader-circle" class="shrink-0 animate-spin text-primary" />
    <div role="status" class="min-w-0 flex-1 wrap-anywhere">
      <template v-if="isCancelling">Stopping the agent…</template>
      <template v-else-if="isQueued">
        The prompt of {{ turn.user.name }} is queued
        <RunnerWait v-if="turn.waitingForRunnerSince" :since="turn.waitingForRunnerSince" />
      </template>
      <template v-else>The agent is working for {{ turn.user.name }}</template>
    </div>
    <UButton
      v-if="can('chat_threads:prompt')"
      label="Cancel turn"
      icon="i-lucide-square"
      color="neutral"
      variant="outline"
      :loading="isCancelling"
      @click="handleCancel"
    />
  </div>
</template>
