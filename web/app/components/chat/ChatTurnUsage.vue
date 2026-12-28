<script setup lang="ts">
const props = defineProps<{ turn: ChatTurn }>()

const milliseconds = computed(() => {
  const { endedAt, startedAt, usage } = props.turn
  if (usage.durationMs > 0) return usage.durationMs
  return startedAt && endedAt ? Date.parse(endedAt) - Date.parse(startedAt) : undefined
})
</script>

<template>
  <p v-if="milliseconds !== undefined" class="text-xs text-muted">
    Took {{ durationText(milliseconds) }}
  </p>
</template>
