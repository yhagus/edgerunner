<script setup lang="ts">
/** How long a turn that ended took, and how many tokens it used. */
const props = defineProps<{ turn: ChatTurn }>()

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
const count = new Intl.NumberFormat('en')
</script>

<template>
  <p class="flex flex-wrap gap-x-3 text-xs text-muted">
    <span v-if="milliseconds !== undefined">Took {{ durationText(milliseconds) }}</span>
    <span v-if="tokens.read + tokens.written > 0">
      {{ count.format(tokens.read) }} tokens read<template v-if="tokens.cached > 0">
        ({{ count.format(tokens.cached) }} from the cache)</template
      >, {{ count.format(tokens.written) }} written
    </span>
  </p>
</template>
