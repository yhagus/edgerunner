<script setup lang="ts">
/** Names who launched a Test Run: a user, or the agent or a schedule for one. */
const props = defineProps<{
  run: Pick<TestRun, 'launchedBy' | 'mode' | 'chatThreadId' | 'scheduledRunName'>
}>()

const text = computed(() => {
  const name = props.run.launchedBy?.name ?? deletedUserName
  // Only the creator of the Chat Thread learns of it, but nobody else explores.
  const isByAgent = Boolean(props.run.chatThreadId) || !isLaunchMode(props.run.mode)
  if (isByAgent) return `by the agent for ${name}`
  // The name outlives the Scheduled Run, its ID does not.
  return props.run.scheduledRunName ? `on schedule for ${name}` : `by ${name}`
})
</script>

<template>
  <span>{{ text }}</span>
</template>
