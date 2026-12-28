<script setup lang="ts">
/**
 * One prompt with everything the agent did about it. It names who sent it: in a
 * thread from before they were private, that can be somebody else.
 */
const props = defineProps<{
  turn: ChatTurn
  /** Whether the turn ends while the user watches, so that a failure is news to screen readers. */
  isWatched: boolean
}>()

const groups = computed(() => groupTurnItems(props.turn.items))
const isActive = computed(() => isActiveTurn(props.turn))

/** Why the turn has no regular end, if so. */
const ending = computed(() => {
  const { failure, startedAt, status } = props.turn
  if (status === 'cancelled') {
    return {
      color: 'neutral' as const,
      icon: 'i-lucide-circle-stop',
      title: 'This turn was cancelled',
      description: startedAt
        ? 'What the agent did until then is kept.'
        : 'The agent had not started yet.',
    }
  }
  if (!failure) return undefined
  return {
    color: 'error' as const,
    icon: 'i-lucide-circle-alert',
    title: failureTitles[failure.code] ?? 'This turn failed',
    description: failure.message,
  }
})
</script>

<template>
  <article :aria-label="`Turn ${turn.number} by ${turn.user.name}`" class="space-y-3 text-sm">
    <header class="space-y-1 rounded-md border border-default bg-muted px-3 py-2">
      <p class="flex flex-wrap items-baseline gap-x-2 text-xs text-muted">
        <span class="text-sm font-medium wrap-anywhere text-highlighted">{{ turn.user.name }}</span>
        <NuxtTime :datetime="turn.createdAt" date-style="medium" time-style="short" />
      </p>
      <ChatTurnAttachments v-if="turn.attachments?.length" :turn="turn" />
      <p class="whitespace-pre-wrap wrap-anywhere">{{ turn.prompt }}</p>
    </header>

    <div class="space-y-2">
      <template v-for="(item, index) in groups" :key="index">
        <ChatToolGroup v-if="Array.isArray(item)" :tools="item" :is-turn-active="isActive" />
        <ChatNotice
          v-else-if="item.type === 'notice'"
          :kind="item.notice"
          :text="item.text"
          :retry-count="item.retryCount"
          :retrying="isActive && index === groups.length - 1"
        />
        <AgentMarkdown v-else :source="item.text" :repositories="turn.repositories" />
      </template>
    </div>

    <p v-if="turn.itemsTruncated" class="text-sm text-muted">
      The agent did more than fits here. Some of it is left out, but its last answer is complete.
    </p>
    <UAlert
      v-if="ending"
      :role="isWatched && ending.color === 'error' ? 'alert' : undefined"
      variant="subtle"
      v-bind="ending"
    />
    <template v-if="!isActive">
      <ChatTurnAssets :assets="turn.assets" :is-watched="isWatched" />
      <ChatTurnUsage :turn="turn" />
    </template>
  </article>
</template>
