<script setup lang="ts">
const props = defineProps<{ tools: ChatToolUse[]; isTurnActive: boolean }>()

const pending = computed(() => props.tools.filter((tool) => tool.status === 'running').length)
const failed = computed(() => props.tools.filter((tool) => tool.status === 'failed').length)
const summary = computed(() => {
  const count = props.tools.length
  const parts = [count === 1 ? '1 tool call' : `${count} tool calls`]
  if (pending.value) parts.push(`${pending.value} ${props.isTurnActive ? 'running' : 'unfinished'}`)
  if (failed.value) parts.push(`${failed.value} failed`)
  return parts.join(' · ')
})
</script>

<template>
  <UChatTool
    :text="summary"
    icon="i-lucide-list-checks"
    :loading="isTurnActive && pending > 0"
    :error="failed > 0"
    :ui="{ trigger: 'min-h-8', body: 'pt-0' }"
    unmount-on-hide
  >
    <div class="ms-2 border-s border-default ps-3">
      <ChatToolCall
        v-for="(tool, index) in tools"
        :key="index"
        :tool="tool"
        :is-turn-active="isTurnActive"
      />
    </div>
  </UChatTool>
</template>
