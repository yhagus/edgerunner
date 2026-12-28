<script setup lang="ts">
/** A tool that the agent used. Its input and output open on demand, as plain text. */
const props = defineProps<{ tool: ChatToolUse; isTurnActive: boolean }>()

const isRunning = computed(() => props.tool.status === 'running' && props.isTurnActive)
const name = computed(() => readableToolName(props.tool.name))
/** Starts with a space, or screen readers read "Readsrc/cart.ts". */
const target = computed(() => {
  const text = toolTarget(props.tool.input)
  return text && ` ${text}`
})

const outcome = computed(() => {
  const { output, outputTruncated, status } = props.tool
  if (isRunning.value) return 'Still running'
  if (status === 'running') return 'The turn ended before this was done'
  if (!output) return outputTruncated ? 'Too large to show' : 'No output'
  return undefined
})
</script>

<template>
  <UChatTool
    :text="name"
    :suffix="target"
    icon="i-lucide-wrench"
    :loading="isRunning"
    :error="tool.status === 'failed'"
    variant="inline"
    :ui="{ trigger: 'min-h-8', body: 'rounded-md bg-muted p-3 mb-2' }"
    unmount-on-hide
  >
    <div class="space-y-2 text-xs">
      <div v-if="tool.input || tool.inputTruncated">
        <p class="mb-1 font-medium text-muted">Input</p>
        <p v-if="!tool.input" class="text-muted">Too large to show</p>
        <pre v-else class="max-h-60 text-default overflow-auto whitespace-pre-wrap wrap-anywhere">{{
          formattedJson(tool.input)
        }}</pre>
      </div>
      <div>
        <p class="mb-1 font-medium text-muted">
          {{ tool.status === 'failed' ? 'Failed with' : 'Output' }}
        </p>
        <p v-if="outcome" class="text-muted">{{ outcome }}</p>
        <template v-else>
          <pre class="max-h-80 text-default overflow-auto whitespace-pre-wrap wrap-anywhere">{{
            tool.output
          }}</pre>
          <p v-if="tool.outputTruncated" class="mt-1 text-muted">The rest is left out.</p>
        </template>
      </div>
    </div>
  </UChatTool>
</template>
