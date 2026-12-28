<script setup lang="ts">
/** Something that got in the way of the agent. */
const props = defineProps<{ kind: string; text: string; retryCount?: number; retrying: boolean }>()

const explanation = computed(() => {
  if (props.kind === 'mcp_unavailable') {
    return `The MCP server “${props.text}” of the Agent Profile did not connect, so its tools are missing.`
  }
  if (props.kind === 'tool_denied')
    return `The agent asked for something it may not do: ${props.text}`
  if (props.retryCount) {
    const count = props.retryCount
    const summary = props.retrying
      ? `Retrying… (${count})`
      : `Retried ${count} ${count === 1 ? 'time' : 'times'}`
    return props.text && props.text !== 'unknown' ? `${summary} · ${props.text}` : summary
  }
  return props.text
})
</script>

<template>
  <p v-if="explanation" class="flex items-start gap-1.5 text-sm text-muted">
    <UIcon :name="retryCount ? 'i-lucide-refresh-cw' : 'i-lucide-info'" class="mt-0.5 shrink-0" />
    <span class="min-w-0 whitespace-pre-wrap wrap-anywhere">{{ explanation }}</span>
  </p>
</template>
