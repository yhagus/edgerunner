<script setup lang="ts">
/** Names who launched a Test Run: a user, or the agent or a schedule for one. */
const props = defineProps<{
  run: Pick<TestRun, 'launchedBy' | 'chatThreadId' | 'scheduledRunName'>
}>()

const text = computed(() => {
  const name = props.run.launchedBy?.name ?? 'a deleted user'
  if (props.run.chatThreadId) return `by the agent for ${name}`
  // The name outlives the Scheduled Run, its ID does not.
  return props.run.scheduledRunName ? `on schedule for ${name}` : `by ${name}`
})
</script>

<template>
  <span>{{ text }}</span>
</template>
