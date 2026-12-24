<script setup lang="ts">
/**
 * How long a turn that ended took, how many tokens it used and, for those who
 * may know, what it cost.
 */
const props = defineProps<{ turn: ChatTurn }>()

const { can } = usePermissions()

const milliseconds = computed(() => {
  const { endedAt, startedAt, usage } = props.turn
  if (usage.durationMs > 0) return usage.durationMs
  return startedAt && endedAt ? Date.parse(endedAt) - Date.parse(startedAt) : undefined
})

const tokens = computed(() => {
  const { cacheCreationTokens, cacheReadTokens, inputTokens, outputTokens } = props.turn.usage
  const read = inputTokens + cacheCreationTokens + cacheReadTokens
  return { read, cached: cacheReadTokens, written: outputTokens }
})

/** Without the permission the API answers as if the cost was unknown, so nothing is said then. */
const cost = computed(() => {
  const { startedAt, usage } = props.turn
  if (!can('usage:read') || !startedAt) return undefined
  return usage.costKnown ? `Cost ${costText({ usd: usage.costUsd })} (estimate)` : 'Cost unknown'
})
</script>

<template>
  <p class="flex flex-wrap gap-x-3 text-xs text-muted">
    <span v-if="milliseconds !== undefined">Took {{ durationText(milliseconds) }}</span>
    <span v-if="tokens.read + tokens.written > 0">
      {{ numberText(tokens.read) }} tokens read<template v-if="tokens.cached > 0">
        ({{ numberText(tokens.cached) }} from the cache)</template
      >, {{ numberText(tokens.written) }} written
    </span>
    <span v-if="cost">{{ cost }}</span>
  </p>
</template>
