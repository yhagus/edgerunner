<script setup lang="ts">
/** Something that got in the way of the agent. */
const props = defineProps<{ kind: string; text: string }>()

const explanation = computed(() => {
  if (props.kind === 'mcp_unavailable') {
    return `The MCP server “${props.text}” of the Agent Profile did not connect, so its tools are missing.`
  }
  if (props.kind === 'tool_denied')
    return `The agent asked for something it may not do: ${props.text}`
  if (props.kind === 'retry') return `A request to the model is repeated: ${props.text}`
  return props.text
})
</script>

<template>
  <p v-if="explanation" class="flex items-start gap-1.5 text-sm text-muted">
    <UIcon name="i-lucide-info" class="mt-0.5 shrink-0" />
    <span class="min-w-0 whitespace-pre-wrap wrap-anywhere">{{ explanation }}</span>
  </p>
</template>
